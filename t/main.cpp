// Runs the real capture file on macOS, one crash per process.
#include "modules/crash_reporter/breakpad_linuxbsd_windows.h"
#include <malloc/malloc.h>
#include <pthread.h>
#include <mach/mach.h>
#include <atomic>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <string>
#include <thread>
#include <unistd.h>
#include <time.h>
#include <signal.h>
#include <spawn.h>
#include <sys/wait.h>
extern char **environ;
static std::atomic<int> locked{0};
static void busy() { for (;;) { void *p[64]; for (auto &x : p) x = malloc(rand() % 4000 + 1); for (auto &x : p) free(x); } }
static void hold(bool forever) {
	vm_address_t *z = nullptr;
	unsigned n = 0;
	malloc_get_all_zones(mach_task_self(), nullptr, &z, &n);
	for (unsigned i = 0; i < n; i++) { auto *y = (malloc_zone_t *)z[i]; if (y->introspect && y->introspect->force_lock) y->introspect->force_lock(y); }
	locked = 1;
	if (forever) for (;;) pause();
	for (volatile long i = 0; i < 3000000000L; i++) {}
	for (unsigned i = 0; i < n; i++) { auto *y = (malloc_zone_t *)z[i]; if (y->introspect && y->introspect->force_unlock) y->introspect->force_unlock(y); }
	for (;;) pause();
}
__attribute__((noinline)) static int deep(volatile char *p) { volatile char b[4096]; b[0] = p[0]; return deep(b) + b[1]; }
__attribute__((noinline)) static void crash_here() { volatile int *p = nullptr; *p = 1; }
static void p_fork() { pid_t p = fork(); if (!p) crash_here(); int s = 0; waitpid(p, &s, 0); printf("fork ended by signal %d\n", WIFSIGNALED(s) ? WTERMSIG(s) : -1); }
int main(int c, char **v) {
	std::string m = v[2];
	breakpad_set_dump_path(v[1]);
	breakpad_cache_identity("app", "Test", "1.0", "4.8", "hash", "macOS", "arch", "release", "", "build", false);
	breakpad_cache_context("{\"scene\": \"res://main.tscn\"}", "");
	std::string health = std::string(v[1]) + "/health.txt";
	breakpad_cache_health(health.c_str(), "crash");
	initialize_breakpad(m != "off");
	if (m == "segv") crash_here();
	if (m == "thread") { std::thread t(crash_here); t.join(); }
	if (m == "stack") { char b[2] = {}; return deep(b); }
	if (m == "abort") abort();
	if (m == "throw") throw 1;
	if (m == "trap") __builtin_trap();
	if (m == "busy") { for (int i = 0; i < 6; i++) std::thread(busy).detach(); usleep(20000 + rand() % 1000); crash_here(); }
	if (m == "busyabort") { for (int i = 0; i < 6; i++) std::thread(busy).detach(); usleep(20000); abort(); }
	if (m == "held") { std::thread(hold, true).detach(); while (!locked) {} crash_here(); }
	if (m == "released") { std::thread(hold, false).detach(); while (!locked) {} crash_here(); }
	if (m == "manual") { breakpad_write_minidump(); printf("still here %s\n", breakpad_last_dump_path()); return 0; }
	if (m == "hang") { breakpad_watchdog_enable(true); for (int i = 0; i < 6; i++) std::thread(busy).detach(); std::thread t([] { for (int i = 0; i < 20; i++) breakpad_write_hang(); }); t.join(); printf("still here\n"); fflush(stdout); _exit(0); }
	if (m == "after") { breakpad_watchdog_enable(true); breakpad_write_hang(); breakpad_watchdog_enable(false); breakpad_write_minidump(); crash_here(); }
	if (m == "raise") { raise(SIGABRT); sleep(3); }
	if (m == "outside") { std::system(("kill -ABRT " + std::to_string(getpid())).c_str()); sleep(3); }
	if (m == "twoabort") { for (int i = 0; i < 6; i++) std::thread([] { abort(); }).detach(); sleep(40); }
	// The second crash comes after 6 s, when the other threads run again.
	if (m.rfind("late", 0) == 0) {
		std::thread([m] { usleep(300000); time_t s = time(nullptr); while (time(nullptr) - s < 6) usleep(10000);
			if (m == "lateabort" || m == "lateabort2") abort();
			if (m == "latesegv" || m == "latesegv2") crash_here();
			if (m == "latemanual") { breakpad_write_minidump(); printf("second report asked\n"); fflush(stdout); }
			for (;;) pause(); }).detach();
		usleep(200000);
		if (m.back() == '2') abort();
		crash_here();
	}
	if (m == "manualthencrash") { std::thread([] { breakpad_write_minidump(); }).detach(); usleep(100000); crash_here(); }
	if (m == "child") {
		for (int i = 0; i < 3; i++) {
			std::string d = std::string(v[1]) + "/none";
			char *a[] = { v[0], (char *)d.c_str(), (char *)"off", nullptr };
			pid_t p = 0; int s = 0;
			posix_spawn(&p, v[0], nullptr, nullptr, a, environ); waitpid(p, &s, 0);
			printf("child ended by signal %d\n", WIFSIGNALED(s) ? WTERMSIG(s) : -1);
			if (!WIFSIGNALED(s)) return 4;
		}
		p_fork();
		return 0;
	}
	if (m == "off") { crash_here(); }
	if (m == "disabled") { disable_breakpad(); crash_here(); }
	return 3;
}
