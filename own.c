// A library of the developer. It crashes in its own function when it is asked to.
#include <pthread.h>
#include <stdint.h>
#include <string.h>
#include <unistd.h>
#ifdef __ANDROID__
#include <sys/system_properties.h>
#endif
typedef struct { int level; void *userdata; void (*init)(void *, int); void (*deinit)(void *, int); } Init;
static void nothing(void *u, int l) { (void)u; (void)l; }
__attribute__((noinline)) void own_open_treasure_chest(volatile int *chest) { *chest = 7; }
__attribute__((noinline)) void own_player_turn(volatile int *chest) { own_open_treasure_chest(chest); __asm__ volatile(""); }
static void *wait_and_crash(void *arg) {
	(void)arg;
#ifdef __ANDROID__
	char value[PROP_VALUE_MAX] = {0};
	__system_property_get("debug.t853.do", value);
	if (strcmp(value, "own") == 0) { sleep(20); own_player_turn((volatile int *)8); }
#endif
	return 0;
}
__attribute__((visibility("default"))) uint8_t own_entry(void *get, void *lib, Init *r) {
	(void)get; (void)lib; r->level = 0; r->userdata = 0; r->init = nothing; r->deinit = nothing;
	pthread_t t; pthread_create(&t, 0, wait_and_crash, 0); pthread_detach(t);
	return 1;
}
