#include <ISmmPlugin.h>
#include <engine2/isource2server.h>
#include <engine2/ivengineserver2.h>
#include <icvar.h>
#include "version_gen.h"
#include <cerrno>
#include <chrono>
#include <fcntl.h>
#include <dirent.h>
#include <cstdlib>
#include <spawn.h>
#include <string>
#include <sys/wait.h>
#include <unistd.h>

PLUGIN_GLOBALVARS();
using Clock = std::chrono::steady_clock;
static IServerGameDLL *server;
static IVEngineServer *engine;
static pid_t child = -1;
static int output = -1;
static std::string partial;
static Clock::time_point pollAt, checkAt;
static bool first = true, checkPending = false;

static void next(const char *msg) {
    META_CONPRINTF("[WCS2 Setup] %s\n", msg);
}

static void launch(const char *mode, const char *identity = "") {
    if (child > 0) { next("Busy. Wait for completion, then run wcs_install_status."); return; }
    std::string root = g_SMAPI->GetBaseDir();
    std::string path = root + "/addons/wcs2_installer/bin/linuxsteamrt64/wcs2-setup";
    int fd[2];
    if (pipe2(fd, O_CLOEXEC) != 0) { next("Cannot open pipe. Check process limits, then run wcs_install_check."); return; }
    if (fcntl(fd[0],F_SETFL,O_NONBLOCK)<0) {
        close(fd[0]); close(fd[1]);
        next("Cannot set pipe mode. Check host permissions and run wcs_install_check.");
        return;
    }
    posix_spawn_file_actions_t actions;
    int err = posix_spawn_file_actions_init(&actions);
    if (!err) {
        err = posix_spawn_file_actions_adddup2(&actions,fd[1],STDOUT_FILENO);
        if (!err) err = posix_spawn_file_actions_adddup2(&actions,fd[1],STDERR_FILENO);
        // Avoid leaking game sockets to the helper on SteamRT3 (glibc 2.31).
        DIR *fds = opendir("/proc/self/fd");
        if (!fds) err=errno;
        else {
            while (dirent *entry=readdir(fds)) {
                int n=atoi(entry->d_name);
                if (!err && n>2 && n!=dirfd(fds)) err=posix_spawn_file_actions_addclose(&actions,n);
            }
            closedir(fds);
        }
        char *argv[] = {path.data(),root.data(),const_cast<char*>(mode),const_cast<char*>(identity),nullptr};
        char *env[] = {const_cast<char*>("PATH=/usr/bin:/bin"),nullptr};
        if (!err) err = posix_spawn(&child,path.c_str(),&actions,nullptr,argv,env);
        posix_spawn_file_actions_destroy(&actions);
    }
    close(fd[1]);
    if (err) {
        child = -1;
        close(fd[0]);
        META_CONPRINTF("[WCS2 Setup] Cannot run %s (errno %d). Check upload, chmod 755 and host permissions. Then run wcs_install_check or use SSH setup.\n",path.c_str(),err);
        return;
    }
    output = fd[0];

    checkPending=false;
    partial.clear();
    next("Checking installation. Keep the server running until the next instruction.");
}

static void runtimeCheck() {
    bool css = g_pCVar->FindConCommand("css_plugins").IsValidRef();
    bool mam = g_pCVar->FindConVar("mm_extra_addons").IsValidRef();
    bool wcs = g_pCVar->FindConCommand("wcs_hud_status").IsValidRef();
    META_CONPRINTF("[WCS2 Setup] Runtime commands: CSS=%s MultiAddonManager=%s WCS2=%s\n",
        css?"found":"missing",mam?"found":"missing",wcs?"found":"missing");
    if (wcs) engine->ServerCommand("wcs_hud_status\n");
    if (mam) engine->ServerCommand("mm_extra_addons\n");
    if (!css || !mam || !wcs)
        next("Run meta list and css_plugins list. Check startup errors, restart after installation, then run wcs_install_check.");
    else
        next("Check the output for 3861001356 and model readiness. If pending, wait 90s and run wcs_hud_status. If advised, change map. When ready, join and type !wcs. Optional: wcs_install_admin <SteamID64> CONFIRM.");
}

static void tick() {
    if (!first && !checkPending && child<=0) return;
    auto now = Clock::now();
    if (now < pollAt) return;
    pollAt = now + std::chrono::milliseconds(200);
    if (first) { first=false; launch("install"); }
    if (checkPending && now >= checkAt) { checkPending=false; runtimeCheck(); }
    if (child <= 0) return;
    char buf[2048];
    ssize_t n;
    while ((n=read(output,buf,sizeof(buf)))>0) {
        partial.append(buf,n);
        size_t pos;
        while ((pos=partial.find('\n'))!=std::string::npos) {
            next(partial.substr(0,pos).c_str());
            partial.erase(0,pos+1);
        }
    }
    if (n != 0) return;
    int status=0;
    pid_t done=waitpid(child,&status,WNOHANG);
    if (!done || (done<0 && errno==EINTR)) return;
    close(output); output=-1; child=-1;
    if (done<0 && errno==ECHILD) {
        next("Host collected helper status. Follow the previous instruction. To check loaded plugins run meta list, css_plugins list and wcs_hud_status.");
        return;
    }
    if (done<0 || !WIFEXITED(status)) { next("Helper stopped. Review the log and run wcs_install_check before retrying."); return; }
    if (WEXITSTATUS(status)!=0 && WEXITSTATUS(status)!=10 && WEXITSTATUS(status)!=1)
        next("Helper failed. Check host execution permissions and run wcs_install_check.");
    if (WEXITSTATUS(status)==0) {
        checkPending=true;
        checkAt=now+std::chrono::seconds(12);
    }
}

CON_COMMAND_F(wcs_install_check,"Check installation without changing it",FCVAR_NONE) {
    if (context.GetPlayerSlot().Get()==-1) launch("check");
}
CON_COMMAND_F(wcs_install_status,"Show installation status",FCVAR_NONE) {
    if (context.GetPlayerSlot().Get()==-1) launch("check");
}
CON_COMMAND_F(wcs_install_repair,"Restore missing files only",FCVAR_NONE) {
    if (context.GetPlayerSlot().Get()!=-1) return;
    if (args.ArgC()!=2 || strcmp(args[1],"CONFIRM")) { next("Back up the server. Run wcs_install_repair CONFIRM to install missing files."); return; }
    launch("repair");
}
CON_COMMAND_F(wcs_install_admin,"Add WCS admin permission only",FCVAR_NONE) {
    if (context.GetPlayerSlot().Get()!=-1) return;
    if (args.ArgC()!=3 || strcmp(args[2],"CONFIRM")) { next("Verify the account, then run wcs_install_admin <SteamID64> CONFIRM."); return; }
    launch("admin",args[1]);
}

class Installer : public ISmmPlugin {
    KHook::Virtual<IServerGameDLL,void,bool,bool,bool> frame;
public:
    Installer():frame(&IServerGameDLL::GameFrame,this,nullptr,&Installer::onFrame) {}
    KHook::Return<void> onFrame(IServerGameDLL*,bool,bool,bool) {
        tick();
        return {KHook::Action::Ignore};
    }
    bool Load(PluginId id, ISmmAPI *ismm, char *error, size_t maxlen, bool late) override {
        PLUGIN_SAVEVARS();
        ICvar *cvar=nullptr;
        GET_V_IFACE_CURRENT(GetEngineFactory,cvar,ICvar,CVAR_INTERFACE_VERSION);
        GET_V_IFACE_CURRENT(GetEngineFactory,engine,IVEngineServer,INTERFACEVERSION_VENGINESERVER);
        GET_V_IFACE_ANY(GetServerFactory,server,IServerGameDLL,INTERFACEVERSION_SERVERGAMEDLL);
        g_pCVar=cvar;
        META_CONVAR_REGISTER(FCVAR_RELEASE|FCVAR_GAMEDLL);
        first=true;
        frame.Add(server);
        next("Server console required. Load a map to start. Use wcs_install_status for guidance.");
        return true;
    }
    bool Unload(char *error,size_t maxlen) override {
        if (child>0) { snprintf(error,maxlen,"Wait for WCS2 setup to finish."); return false; }
        frame.Remove(server);
        return true;
    }
    const char *GetAuthor() override {return PLUGIN_AUTHOR;}
    const char *GetName() override {return PLUGIN_DISPLAY_NAME;}
    const char *GetDescription() override {return PLUGIN_DESCRIPTION;}
    const char *GetURL() override {return PLUGIN_URL;}
    const char *GetLicense() override {return PLUGIN_LICENSE;}
    const char *GetVersion() override {return PLUGIN_FULL_VERSION;}
    const char *GetDate() override {return __DATE__;}
    const char *GetLogTag() override {return PLUGIN_LOGTAG;}
};
Installer plugin;
PLUGIN_EXPOSE(Installer,plugin);
