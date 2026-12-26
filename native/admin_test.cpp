#include "admin.h"
#include <cassert>
int main() {
    AdminSelection s;
    auto now=std::chrono::steady_clock::now();
    AdminCandidate p{2,88,"76561198000000000","Player"};
    s.reset({p},now);
    assert(!s.verify("1","root",p,true,now));
    assert(!s.verify("1","other",p,false,now));
    assert(!s.verify("0","wcs",p,false,now));
    assert(s.verify("1","wcs",p,false,now));
    assert(!s.verify("1","root",p,true,now));
    for(auto role:{"wcs","root"}) {
        assert(s.verify("1",role,p,false,now));
        assert(s.verify("1",role,p,true,now));
        assert(!s.verify("1",role,p,true,now));
        assert(s.verify("1",role,p,false,now));
        auto other=p; other.steam="76561198000000001";
        assert(!s.verify("1",role,other,true,now));
        assert(s.verify("1",role,p,false,now));
        other=p; other.user++;
        assert(!s.verify("1",role,other,true,now));
        assert(s.verify("1",role,p,false,now));
        assert(!s.verify("1",role,p,true,now+std::chrono::minutes(2)));
    }
}
