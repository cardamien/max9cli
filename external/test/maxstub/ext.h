// Stand-in for the Max SDK's ext.h, so request_test.c can compile max9cli.server.c without Max.
// m9c_request needs real atoms, symbols, memory and outlet_anything; every other Max call is a no-op.
#ifndef M9C_MAXSTUB_H
#define M9C_MAXSTUB_H
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct { const char *s_name; } t_symbol;
typedef struct { int dummy; } t_object;
typedef struct t_class t_class;
typedef long t_atom_long;
typedef double t_atom_float;
typedef void *(*method)(void *, ...);
enum { A_NOTHING, A_LONG, A_FLOAT, A_SYM, A_OBJ, A_GIMME = 8, A_CANT = 9 };
typedef struct {
	short a_type;
	union { t_atom_long w_long; t_atom_float w_float; t_symbol *w_sym; void *w_obj; } a_w;
} t_atom;

#define MAX_ERR_NONE 0
#define ASSIST_INLET 1
#define CLASS_BOX gensym("box")
#define C74_EXPORT

t_symbol *gensym(const char *s);                                     // defined by the test
void *outlet_anything(void *o, t_symbol *s, short ac, t_atom *av);   // defined by the test

static inline char *sysmem_newptr(long n) { return malloc((size_t)n); }
static inline char *sysmem_resizeptr(void *p, long n) { return realloc(p, (size_t)n); }
static inline void sysmem_freeptr(void *p) { free(p); }
static inline void atom_setsym(t_atom *a, t_symbol *s) { a->a_type = A_SYM; a->a_w.w_sym = s; }
static inline void atom_setlong(t_atom *a, t_atom_long v) { a->a_type = A_LONG; a->a_w.w_long = v; }
static inline void atom_setfloat(t_atom *a, double v) { a->a_type = A_FLOAT; a->a_w.w_float = v; }
static inline void atom_setobj(t_atom *a, void *o) { a->a_type = A_OBJ; a->a_w.w_obj = o; }
static inline long atom_gettype(const t_atom *a) { return a->a_type; }
static inline t_symbol *atom_getsym(const t_atom *a) { return a->a_type == A_SYM ? a->a_w.w_sym : gensym(""); }
static inline t_atom_long atom_getlong(const t_atom *a) { return a->a_type == A_LONG ? a->a_w.w_long : 0; }
static inline t_atom_float atom_getfloat(const t_atom *a) { return a->a_type == A_FLOAT ? a->a_w.w_float : 0; }

#define post(...) ((void)0)
#define object_error(...) ((void)0)
#define qelem_set(...) ((void)0)
#define qelem_free(...) ((void)0)
#define qelem_new(...) NULL
#define clock_new(...) NULL
#define clock_delay(...) ((void)0)
#define clock_unset(...) ((void)0)
#define defer_low(...) ((void)0)
#define object_free(...) ((void)0)
#define object_alloc(...) NULL
#define object_obex_lookup(...) 0
#define object_attr_getobj(...) ((t_object *)NULL)
#define object_attr_setvalueof(...) (-1)
#define object_classname(...) ((t_symbol *)NULL)
#define object_subpatcher(o, idx, arg) ((void)(idx), NULL)
#define attr_args_process(...) ((void)0)
#define outlet_new(...) NULL
#define class_new(...) ((t_class *)NULL)
#define class_addmethod(...) ((void)0)
#define class_register(...) ((void)0)
#define CLASS_ATTR_SYM(...)
#define CLASS_ATTR_LABEL(...)
#define jwind_getcount(...) 0L
#define jwind_getat(...) ((t_object *)NULL)
#define patcherview_get_patcher(...) ((t_object *)NULL)
#define ispatcher(...) 0
#define jpatcher_get_filepath(...) ((t_symbol *)NULL)
#define jpatcher_get_toppatcher(...) ((t_object *)NULL)
#define jpatcher_get_firstobject(...) ((t_object *)NULL)
#define jpatcher_get_firstline(...) ((t_object *)NULL)
#define jbox_get_nextobject(...) ((t_object *)NULL)
#define jbox_get_object(...) ((t_object *)NULL)
#define jbox_get_patcher(...) ((t_object *)NULL)
#define jbox_get_varname(...) ((t_symbol *)NULL)
#define jpatchline_get_nextline(...) ((t_object *)NULL)
#define jpatchline_get_box1(...) ((t_object *)NULL)
#define jpatchline_get_box2(...) ((t_object *)NULL)
#define jpatchline_get_outletnum(...) 0L
#define jpatchline_get_inletnum(...) 0L
#endif
