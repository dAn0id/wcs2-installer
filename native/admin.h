#pragma once
#include <chrono>
#include <string>
#include <vector>

struct AdminCandidate {
    int slot;
    int user;
    std::string steam;
    std::string name;
};

class AdminSelection {
    using Time = std::chrono::steady_clock::time_point;
    std::vector<AdminCandidate> players;
    Time expires{};
    std::string selected, role;
public:
    void reset(const std::vector<AdminCandidate>& list, Time now) {
        players = list;
        selected.clear();
        role.clear();
        expires = now + std::chrono::minutes(2);
    }
    const AdminCandidate *lookup(const std::string& number, Time now) const {
        if (now < expires)
            for (size_t i=0; i<players.size(); ++i)
                if (number == std::to_string(i+1)) return &players[i];
        return nullptr;
    }
    bool verify(const std::string& number, const std::string& choice, const AdminCandidate& current,
                bool confirm, Time now) {
        auto expected = lookup(number,now);
        bool match = expected && expected->slot == current.slot && expected->user == current.user &&
                     !current.steam.empty() && expected->steam == current.steam &&
                     (choice=="wcs" || choice=="root");
        bool valid = match && (!confirm || (selected==number && role==choice));
        selected.clear();
        role.clear();
        if (valid && !confirm) { selected=number; role=choice; }
        return valid;
    }
};
