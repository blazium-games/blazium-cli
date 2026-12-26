# Test only: holds the writer in the middle of a report for SLOW seconds.
import sys
p = 'thirdparty/breakpad/src/client/mac/handler/minidump_generator.cc'; s = open(p).read()
a = '      result = (this->*writers[i])(&local_dir);'; assert s.count(a) == 1
s = s.replace(a, '      for (time_t e = time(nullptr) + g_slow; i == 2 && g_slow && time(nullptr) < e;) usleep(1000);\n' + a)
s = s.replace('namespace google_breakpad {', '#include <stdlib.h>\n#include <unistd.h>\nstatic int g_slow = getenv("SLOW") ? atoi(getenv("SLOW")) : 0;\nnamespace google_breakpad {', 1)
open(p, 'w').write(s)
