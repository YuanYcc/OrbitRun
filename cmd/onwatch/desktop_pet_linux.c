//go:build linux && cgo && orbitdesktop

/* SPDX-License-Identifier: AGPL-3.0-only */
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

typedef struct { int x,y,width,height; } Rect;
typedef int (*EventFn)(void *,void *,void *);
static void *gtk, *cairo, *pix, *area, *win, *sheet;
static int (*gtk_check)(int*,char***);
static void *(*window_new)(int), *(*widget_window)(void*), *(*get_screen)(void*), *(*rgba_visual)(void*), *(*display_default)(void);
static void *(*monitor_at)(void*,int,int);
static void (*workarea)(void*,Rect*);
static int (*widget_scale)(void*), (*composited)(void*);
static void (*title)(void*,const char*), (*widget_resize)(void*,int,int), (*set_default)(void*,int,int),
 (*move)(void*,int,int), (*add)(void*,void*), (*app_paintable)(void*,int), (*show)(void*), (*destroy)(void*),
 (*visual)(void*,void*), (*keep_above)(void*,int), (*skip_taskbar)(void*,int), (*queue_draw)(void*),
 (*main_loop)(void), (*main_quit)(void), (*add_events)(void*,int), (*set_resizable)(void*,int);
static void *(*drawing_new)(void), *(*chooser)(const char*,void*,int,const char*,int,...);
static int (*dialog_run)(void*);
static char *(*chooser_filename)(void*);
static int (*event_button)(void*,unsigned int*), (*event_root)(void*,double*,double*);
static void (*shape)(void*,const void*), (*input_shape)(void*,const void*,int,int);
static unsigned long (*signal_connect)(void*,const char*,void(*)(void),void*,void*,int);
static unsigned int (*set_timeout)(unsigned int,int(*)(void*),void*);
static int (*remove_timeout)(unsigned int);
static int64_t (*monotonic)(void);
static void (*unref)(void*), (*gfree)(void*);
static void *(*loader_new)(const char*,void**), *(*loader_get_pix)(void*);
static int (*loader_write)(void*,const unsigned char*,unsigned long,void**), (*loader_close)(void*,void**);
static void *(*ref)(void*);

static void (*cr_save)(void*), (*cr_restore)(void*), (*cr_scale)(void*,double,double), (*cr_translate)(void*,double,double),
 (*cr_paint)(void*), (*cr_clip)(void*), (*cr_rectangle)(void*,double,double,double,double), (*cr_filter)(void*,int),
 (*cr_operator)(void*,int), (*cr_use_pixbuf)(void*,void*,double,double), (*cr_destroy)(void*), (*surface_destroy)(void*),
 (*region_destroy)(void*);
static void *(*cr_source)(void*), *(*surface_image)(int,int,int), *(*cr_new)(void*), *(*region_from_surface)(void*);
static int (*cr_surface_status)(void*), (*cr_region_status)(void*);

typedef struct {
 int fw,fh,cols,n,period,step,idle,gs,gc,w,h,x,y,dir,frame,pause,drag,resized,shown_shape,gesture;
 int drag_x,drag_y,down_x,down_y,alpha;
 int64_t phase_start,until,last;
 double carry;
 unsigned int timer;
 Rect bounds;
} Pet;
static Pet p;

static void *symbol(const char *s) {
 void *r=dlsym(gtk,s);
 if(!r)r=dlsym(cairo,s);
 if(!r)r=dlsym(pix,s);
 return r;
}
#define GET(var,name) do{*(void**)(&(var))=symbol(name);if(!(var))return name;}while(0)
const char *orp_pet_init(void) {
 gtk=dlopen("libgtk-3.so.0",RTLD_NOW|RTLD_LOCAL);
 cairo=dlopen("libcairo.so.2",RTLD_NOW|RTLD_LOCAL);
 pix=dlopen("libgdk_pixbuf-2.0.so.0",RTLD_NOW|RTLD_LOCAL);
 if(!gtk||!cairo||!pix)return "GTK3/Cairo/GdkPixbuf runtime is missing";
 GET(gtk_check,"gtk_init_check");
 if(!gtk_check(NULL,NULL))return "Cannot open the X11 display";
 unsigned long (*x11_type)(void); int (*is_type)(void*,unsigned long);
 GET(x11_type,"gdk_x11_display_get_type");GET(is_type,"g_type_check_instance_is_a");
 GET(display_default,"gdk_display_get_default");
 if(!is_type(display_default(),x11_type()))return "Desktop companions require an X11 session";
 GET(window_new,"gtk_window_new");GET(widget_window,"gtk_widget_get_window");GET(get_screen,"gtk_widget_get_screen");
 GET(rgba_visual,"gdk_screen_get_rgba_visual");GET(display_default,"gdk_display_get_default");
 GET(monitor_at,"gdk_display_get_monitor_at_point");GET(workarea,"gdk_monitor_get_workarea");GET(widget_scale,"gtk_widget_get_scale_factor");
 GET(composited,"gdk_screen_is_composited");GET(title,"gtk_window_set_title");
 GET(widget_resize,"gtk_widget_set_size_request");GET(set_default,"gtk_window_set_default_size");
 GET(move,"gtk_window_move");GET(add,"gtk_container_add");GET(app_paintable,"gtk_widget_set_app_paintable");
 GET(show,"gtk_widget_show_all");GET(destroy,"gtk_widget_destroy");GET(visual,"gtk_widget_set_visual");
 GET(keep_above,"gtk_window_set_keep_above");GET(skip_taskbar,"gtk_window_set_skip_taskbar_hint");
 GET(queue_draw,"gtk_widget_queue_draw");GET(main_loop,"gtk_main");GET(main_quit,"gtk_main_quit");
 GET(add_events,"gtk_widget_add_events");GET(set_resizable,"gtk_window_set_resizable");GET(drawing_new,"gtk_drawing_area_new");
 GET(chooser,"gtk_file_chooser_dialog_new");GET(dialog_run,"gtk_dialog_run");GET(chooser_filename,"gtk_file_chooser_get_filename");
 GET(event_button,"gdk_event_get_button");GET(event_root,"gdk_event_get_root_coords");
 GET(shape,"gtk_widget_shape_combine_region");GET(input_shape,"gdk_window_input_shape_combine_region");
 GET(signal_connect,"g_signal_connect_data");GET(set_timeout,"g_timeout_add");GET(remove_timeout,"g_source_remove");
 GET(monotonic,"g_get_monotonic_time");GET(unref,"g_object_unref");GET(ref,"g_object_ref");GET(gfree,"g_free");
 GET(loader_new,"gdk_pixbuf_loader_new_with_type");GET(loader_get_pix,"gdk_pixbuf_loader_get_pixbuf");
 GET(loader_write,"gdk_pixbuf_loader_write");GET(loader_close,"gdk_pixbuf_loader_close");
 GET(cr_save,"cairo_save");GET(cr_restore,"cairo_restore");GET(cr_scale,"cairo_scale");
 GET(cr_translate,"cairo_translate");GET(cr_paint,"cairo_paint");GET(cr_clip,"cairo_clip");
 GET(cr_rectangle,"cairo_rectangle");GET(cr_filter,"cairo_pattern_set_filter");GET(cr_operator,"cairo_set_operator");
 GET(cr_use_pixbuf,"gdk_cairo_set_source_pixbuf");GET(cr_destroy,"cairo_destroy");GET(cr_source,"cairo_get_source");
 GET(surface_destroy,"cairo_surface_destroy");GET(surface_image,"cairo_image_surface_create");
 GET(cr_new,"cairo_create");GET(region_from_surface,"gdk_cairo_region_create_from_surface");
 GET(region_destroy,"cairo_region_destroy");GET(cr_surface_status,"cairo_surface_status");GET(cr_region_status,"cairo_region_status");
 return NULL;
}
char *orp_pet_picker(void) {
 void *d=chooser("选择桌宠素材 (.opet)",NULL,0,"_取消",-6,"_打开",-3,NULL);
 if(!d)return NULL;
 char *out=dialog_run(d)==-3?chooser_filename(d):NULL;
 destroy(d);return out;
}
void orp_pet_free(void *a){gfree(a);}
static int max(int a,int b){return a>b?a:b;}
static int min(int a,int b){return a<b?a:b;}
static int clamp(int x,int a,int b){return max(a,min(x,b));}
static int64_t millis(void){return monotonic()/1000;}
static void refresh_bounds(int x,int y) {
 void *m=monitor_at(display_default(),x,y);
 if(m)workarea(m,&p.bounds);
}
static void position(int x,int y) {
 p.x=clamp(x,p.bounds.x,p.bounds.x+p.bounds.width-p.w);
 p.y=clamp(y,p.bounds.y,p.bounds.y+p.bounds.height-p.h);
 move(win,p.x,p.y);
}
static void draw_sprite(void *cr) {
 cr_save(cr);cr_operator(cr,0);cr_paint(cr);cr_operator(cr,2);
 cr_rectangle(cr,0,0,p.w,p.h);cr_clip(cr);
 if(p.dir<0){cr_translate(cr,p.w,0);cr_scale(cr,-1,1);}
 cr_scale(cr,(double)p.w/p.fw,(double)p.h/p.fh);
 cr_use_pixbuf(cr,sheet,-(p.frame%p.cols)*p.fw,-(p.frame/p.cols)*p.fh);
 cr_filter(cr_source(cr),2);  // CAIRO_FILTER_BEST, source not flattened or HTML-downsampled.
 cr_paint(cr);cr_restore(cr);
}
static int on_draw(void *w,void *cr,void *u) {
 (void)w;(void)u;
 draw_sprite(cr);
 int key=p.frame*2+(p.dir<0);
 if(key!=p.shown_shape||p.resized){
   p.shown_shape=key;p.resized=0;
   void *surface=surface_image(0,p.w,p.h);
   if(surface&&cr_surface_status(surface)==0){
     void *ctx=cr_new(surface);draw_sprite(ctx);cr_destroy(ctx);
     void *mask=region_from_surface(surface);
     if(mask&&cr_region_status(mask)==0){
       void *native=widget_window(win);
       if(native)input_shape(native,mask,0,0);
       if(!p.alpha){
         // GTK prepared this paint context with the previous X11 clip.
         // Newly revealed pixels (especially a return to the idle silhouette)
         // need one additional repaint after installing the new window mask.
         shape(win,mask);
         queue_draw(area);
       }
     }
     if(mask)region_destroy(mask);
   }
   if(surface)surface_destroy(surface);
 }
 return 1;
}
static int tick(void *);
static void schedule(int delay){if(p.timer)remove_timeout(p.timer);p.timer=set_timeout((unsigned)max(1,delay),tick,NULL);}
static void idle(int delay) {
 p.last=0;p.phase_start=0;p.frame=p.idle;p.carry=0;p.gesture=0;
 queue_draw(area);
 if(p.timer){remove_timeout(p.timer);p.timer=0;}
 if(delay>0)schedule(delay);
}
static void walk(void) {
 int64_t now=millis();
 p.phase_start=now;p.last=now;p.until=now+4100;p.carry=0;p.gesture=0;
 schedule(1);
}
static int tick(void *u) {
 (void)u;
 p.timer=0;
 if(p.drag)return 0;
 int64_t now=millis();
 if(p.gesture){
   if(now>=p.until){idle(p.pause?0:20000);return 0;}
   double u=(double)(now-p.phase_start)/1600.;
   double bend=u<.44?u/.44:(1-u)/.56;
   int f=p.gs+(int)((p.gc-1)*bend*bend*(3-2*bend)+.5);
   if(f!=p.frame){p.frame=f;queue_draw(area);}
   schedule(33);return 0;
 }
 if(p.pause)return 0;
 if(!p.phase_start){walk();return 0;}
 if(now>=p.until){idle(20000+((unsigned)now%14000));return 0;}
 double speed=(double)(p.step>0?p.step:p.fw/3)*p.w/p.fw*1000/p.period;
 int ms=(int)(now-p.last);p.last=now;
 p.carry+=speed*min(ms,120)/1000.;
 int advance=(int)p.carry;p.carry-=advance;
 int x=p.x+p.dir*advance, right=p.bounds.x+p.bounds.width-p.w;
 if(x<=p.bounds.x){x=p.bounds.x;p.dir=1;}
 if(x>=right){x=right;p.dir=-1;}
 if(x!=p.x)position(x,p.y);
 int i=(int)(((now-p.phase_start)%p.period)*p.n/p.period);
 if(i!=p.frame||p.shown_shape!=i*2+(p.dir<0)){p.frame=i;queue_draw(area);}
 schedule(33);return 0;
}
static int pressed(void *w,void *e,void *u) {
 (void)w;(void)u;
 unsigned int key;double x,y;
 if(!event_button(e,&key))return 0;
 if(key==3){destroy(win);return 1;}
 if(key==2){
   if(p.gc){
      p.gesture=1;p.phase_start=millis();p.until=p.phase_start+1600;
      p.frame=p.gs;queue_draw(area);schedule(1);
   }
   return 1;
 }
 if(key!=1||!event_root(e,&x,&y))return 0;
 p.drag=1;p.down_x=(int)x;p.down_y=(int)y;p.drag_x=p.down_x-p.x;p.drag_y=p.down_y-p.y;
 if(p.timer){remove_timeout(p.timer);p.timer=0;}
 return 1;
}
static int motion(void *w,void *e,void *u) {
 (void)w;(void)u;
 double x,y;
 if(!p.drag||!event_root(e,&x,&y))return 0;
 if(abs((int)x-p.down_x)>6||abs((int)y-p.down_y)>6)p.drag=2;
 if(p.drag==2){refresh_bounds((int)x,(int)y);position((int)x-p.drag_x,(int)y-p.drag_y);}
 return 1;
}
static int released(void *w,void *e,void *u) {
 (void)w;(void)u;
 unsigned int key;
 if(!p.drag||!event_button(e,&key)||key!=1)return 0;
 int dragged=p.drag==2;p.drag=0;
 if(!dragged)p.pause=!p.pause;
 if(p.pause)idle(0);
 else if(dragged)idle(2000);
 else walk(); // Explicit resume interrupts the wait and begins now.
 return 1;
}
static void closed(void *w,void *u) {
 (void)w;(void)u;if(p.timer){remove_timeout(p.timer);p.timer=0;}main_quit();
}
const char *orp_pet_run(const char *name, const unsigned char *png, unsigned long len,
    int w,int h,int cols,int n,int period,int step,int idle_frame,int gs,int gc) {
 void *loader=loader_new("png",NULL);
 if(!loader)return "Cannot create PNG decoder";
 int ok=loader_write(loader,png,len,NULL);
 int finish=loader_close(loader,NULL);
 void *decoded=ok&&finish?loader_get_pix(loader):NULL;
 if(decoded)sheet=ref(decoded);
 unref(loader);
 if(!sheet)return "Invalid PNG atlas";
 p=(Pet){.fw=w,.fh=h,.cols=cols,.n=n,.period=period,.step=step,.idle=idle_frame,
   .gs=gs,.gc=gc,.frame=idle_frame,.dir=1,.shown_shape=-1};
 win=window_new(1);area=drawing_new();  // GTK_WINDOW_POPUP: a real, movable X11 desktop surface.
 if(!win||!area){unref(sheet);return "Cannot create desktop overlay";}
 char buffer[256];snprintf(buffer,sizeof(buffer),"OrbitRun Pet - %s",name);title(win,buffer);
 void *screen=get_screen(win);
 p.alpha=composited(screen);
 void *v=rgba_visual(screen);if(v)visual(win,v);else p.alpha=0;
 app_paintable(win,1);app_paintable(area,1);keep_above(win,1);skip_taskbar(win,1);set_resizable(win,0);
 p.bounds=(Rect){0,0,1024,768};
 refresh_bounds(0,0);
 const int scale=max(1,widget_scale(win));
 p.h=min(p.bounds.height/2,max(1,h/scale));p.h=max(1,p.h);
 p.w=max(1,(p.h*w+h/2)/h);
 if(p.w>p.bounds.width){p.w=p.bounds.width;p.h=max(1,p.w*h/w);}
 set_default(win,p.w,p.h);widget_resize(area,p.w,p.h);add(win,area);
 add_events(area,(1<<2)|(1<<8)|(1<<9));
 signal_connect(area,"draw",(void(*)(void))on_draw,NULL,NULL,0);
 signal_connect(area,"button-press-event",(void(*)(void))pressed,NULL,NULL,0);
 signal_connect(area,"button-release-event",(void(*)(void))released,NULL,NULL,0);
 signal_connect(area,"motion-notify-event",(void(*)(void))motion,NULL,NULL,0);
 signal_connect(win,"destroy",(void(*)(void))closed,NULL,NULL,0);
 int range=max(1,p.bounds.width-p.w-32);
 position(p.bounds.x+16+((unsigned)getpid()*79u)%(unsigned)range,p.bounds.y+p.bounds.height-p.h-4);
 show(win);idle(400);main_loop();unref(sheet);sheet=NULL;return NULL;
}
