#include "gdextension_interface.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
static GDExtensionClassLibraryPtr library;
static GDExtensionInterfaceStringNameNewWithLatin1Chars new_name;
static GDExtensionInterfaceClassdbConstructObject construct;
static GDExtensionInterfaceObjectSetInstance set_instance;
static void *n_class, *n_parent, *n_mix, *n_playing;
static int ended, alive;
static GDExtensionObjectPtr create(void *u) {
	GDExtensionObjectPtr o = construct(&n_parent);
	set_instance(o, &n_class, malloc(8));
	alive++;
	return o;
}
static void release(void *u, GDExtensionClassInstancePtr i) {
	alive--;
	printf(ended ? "EXT LATE FREE\n" : "EXT FREE\n");
	fflush(stdout);
	free(i);
}
static void mix(GDExtensionClassInstancePtr i, const GDExtensionConstTypePtr *a, GDExtensionTypePtr r) {
	if (ended) { printf("EXT LATE MIX\n"); fflush(stdout); }
	int64_t frames = *(const int64_t *)a[2];
	memset(*(void *const *)a[0], 0, frames * 8);
	*(int64_t *)r = frames;
}
static void playing(GDExtensionClassInstancePtr i, const GDExtensionConstTypePtr *a, GDExtensionTypePtr r) { *(uint8_t *)r = 1; }
static GDExtensionClassCallVirtual get_virtual(void *u, GDExtensionConstStringNamePtr n) {
	void *name = *(void *const *)n;
	return name == n_mix ? mix : name == n_playing ? playing : NULL;
}
static GDExtensionInterfaceGetProcAddress get_proc;
static void init(void *u, GDExtensionInitializationLevel level) {
	if (level != GDEXTENSION_INITIALIZATION_SCENE) return;
	new_name(&n_class, "ExtPlayback", 0);
	new_name(&n_parent, "AudioStreamPlayback", 0);
	new_name(&n_mix, "_mix", 0);
	new_name(&n_playing, "_is_playing", 0);
	GDExtensionClassCreationInfo2 info = { 0 };
	info.is_exposed = 1;
	info.create_instance_func = create;
	info.free_instance_func = release;
	info.get_virtual_func = (void *)get_virtual;
	((GDExtensionInterfaceClassdbRegisterExtensionClass2)get_proc("classdb_register_extension_class2"))(library, &n_class, &n_parent, &info);
}
static void deinit(void *u, GDExtensionInitializationLevel level) {
	if (level != GDEXTENSION_INITIALIZATION_SCENE) return;
	ended = 1;
	printf("EXT END alive %d\n", alive);
	fflush(stdout);
	((GDExtensionInterfaceClassdbUnregisterExtensionClass)get_proc("classdb_unregister_extension_class"))(library, &n_class);
}
GDExtensionBool ext_init(GDExtensionInterfaceGetProcAddress p, GDExtensionClassLibraryPtr l, GDExtensionInitialization *r) {
	get_proc = p;
	library = l;
	new_name = (GDExtensionInterfaceStringNameNewWithLatin1Chars)p("string_name_new_with_latin1_chars");
	construct = (GDExtensionInterfaceClassdbConstructObject)p("classdb_construct_object");
	set_instance = (GDExtensionInterfaceObjectSetInstance)p("object_set_instance");
	r->minimum_initialization_level = GDEXTENSION_INITIALIZATION_SCENE;
	r->initialize = init;
	r->deinitialize = deinit;
	return 1;
}
