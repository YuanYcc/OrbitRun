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
// Satellite popup is independent of the moving sprite's alpha/input mask.
static void *speech_win,*speech_btn,*speech_label;
static uintptr_t speaker;
static unsigned int speech_timer,grab_timer;
static int speech_open,speech_quota;
static char *line_text;
extern char *orp_native_tap(uintptr_t, long long, int *);
static void *(*button_new)(const char*),*(*bin_child)(void*),*(*default_seat)(void*),*(*seat_pointer)(void*);
static void (*label_text)(void*,const char*),(*label_wrap)(void*,int),(*max_width_chars)(void*,int),
 (*widget_hide)(void*),(*window_size)(void*,int*,int*),(*window_resize)(void*,int,int),(*window_focus)(void*,int),
 (*get_device_state)(void*,void*,double*,unsigned int*),(*preferred)(void*,void*,void*);
static int (*event_kind)(void*);
static void place_speech(void);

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
 GET(button_new,"gtk_button_new_with_label");GET(bin_child,"gtk_bin_get_child");
 GET(label_text,"gtk_label_set_text");GET(label_wrap,"gtk_label_set_line_wrap");GET(max_width_chars,"gtk_label_set_max_width_chars");
 GET(widget_hide,"gtk_widget_hide");GET(window_size,"gtk_window_get_size");GET(window_resize,"gtk_window_resize");GET(window_focus,"gtk_window_set_accept_focus");
 GET(preferred,"gtk_widget_get_preferred_size");GET(event_kind,"gdk_event_get_event_type");
 GET(default_seat,"gdk_display_get_default_seat");GET(seat_pointer,"gdk_seat_get_pointer");GET(get_device_state,"gdk_device_get_state");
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
 move(win,p.x,p.y);place_speech();
}
// All coordinates are GTK logical pixels, including on scaled/Multi-monitor X11.
static int hide_speech(void *unused) {
 (void)unused;speech_timer=0;speech_open=0;if(speech_win)widget_hide(speech_win);return 0;
}
static void place_speech(void) {
 if(!speech_open||!speech_win)return;
 int w=0,h=0;window_size(speech_win,&w,&h);
 int x=clamp(p.x+(p.w-w)/2,p.bounds.x,p.bounds.x+p.bounds.width-w);
 int y=p.y-h-4;if(y<p.bounds.y)y=p.y+p.h+4;
 move(speech_win,x,clamp(y,p.bounds.y,p.bounds.y+p.bounds.height-h));
}
static void speech_draw(int life) {
 if(!speech_win||!line_text)return;
 label_text(speech_label,speech_quota?"暂无已确认的额度":line_text);
 if(speech_timer){remove_timeout(speech_timer);speech_timer=0;}
 speech_open=1; show(speech_win);
 struct {int width,height;} natural;preferred(speech_btn,NULL,&natural);
 window_resize(speech_win,natural.width,natural.height);place_speech();
 speech_timer=set_timeout((unsigned)life,hide_speech,NULL);
}
static void speech_clicked(void *button,void *unused) {
 (void)button;(void)unused;if(speech_open){speech_quota=!speech_quota;speech_draw(5000);}
}
static void speech_alloc(void *w,void *a,void *u){(void)w;(void)a;(void)u;place_speech();}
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
 if(p.drag==2)return 0;
 int64_t now=millis();
 if(p.gesture==2){
   if(now<p.until){double phase=(double)(now-p.phase_start)/(p.until-p.phase_start);
     int i=(int)(phase*p.n);p.frame=min(i,p.n-1);
     double speed=(double)(p.step>0?p.step:p.fw/3)*p.w/p.fw*1000/p.period;
     p.carry+=speed*.75*min(80,(int)(now-p.last))/1000.;p.last=now;int step=(int)p.carry;p.carry-=step;
     if(step)position(p.x+p.dir*step,p.y);queue_draw(area);schedule(33);return 0;}
   if(p.gc>1){p.gesture=1;p.phase_start=now;p.until=now+1600;}else{idle(p.pause?0:20000);return 0;}
 }
 if(p.gesture==1){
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
static void disarm_grab(void){if(grab_timer){remove_timeout(grab_timer);grab_timer=0;}}
static void abandon_press(void){
 int dragging=p.drag==2;p.drag=0;disarm_grab();if(dragging)idle(p.pause?0:2000);
}
static int check_button(void *unused){
 (void)unused;grab_timer=0;if(!p.drag)return 0;
 void *seat=default_seat(display_default()), *dev=seat?seat_pointer(seat):NULL,*native=widget_window(win);
 unsigned int mods=0;if(dev&&native)get_device_state(dev,native,NULL,&mods);
 if(!dev||!native||!(mods&(1u<<8))){abandon_press();return 0;}
 grab_timer=set_timeout(180,check_button,NULL);return 0;
}
static int grab_broken(void *w,void *e,void *u){(void)w;(void)e;(void)u;abandon_press();return 0;}
static int pressed(void *w,void *e,void *u) {
 (void)w;(void)u;
 unsigned int key;double x,y;
 if(event_kind(e)!=4||!event_button(e,&key))return 0; // ignore synthetic double/triple presses
 if(key==3){destroy(win);return 1;}
 if(key==2){p.pause=!p.pause;if(p.pause)idle(0);else walk();return 1;}
 if(key!=1||!event_root(e,&x,&y))return 0;
 p.drag=1;p.down_x=(int)x;p.down_y=(int)y;p.drag_x=p.down_x-p.x;p.drag_y=p.down_y-p.y;
 disarm_grab();grab_timer=set_timeout(180,check_button,NULL);
 return 1;
}
static int motion(void *w,void *e,void *u) {
 (void)w;(void)u;
 double x,y;
 if(!p.drag||!event_root(e,&x,&y))return 0;
 if(p.drag==1&&(abs((int)x-p.down_x)>6||abs((int)y-p.down_y)>6)){
   p.drag=2;idle(0);
   if(speech_timer){remove_timeout(speech_timer);speech_timer=0;}hide_speech(NULL);
 }
 if(p.drag==2){refresh_bounds((int)x,(int)y);position((int)x-p.drag_x,(int)y-p.drag_y);}
 return 1;
}
static int released(void *w,void *e,void *u) {
 (void)w;(void)u;
 unsigned int key;
 if(!p.drag||!event_button(e,&key)||key!=1)return 0;
 int dragged=p.drag==2;p.drag=0;disarm_grab();
 if(!dragged){
   int kind=0;char *next=orp_native_tap(speaker,(long long)millis(),&kind);
   if(!next)return 1;free(line_text);line_text=next;speech_quota=0;speech_draw(kind==2?1000:5000);
   if(kind==2)return 1;
   p.dir=p.down_x<p.x+p.w/2?-1:1;
   if((p.dir>0&&p.x+p.w+12>=p.bounds.x+p.bounds.width)||(p.dir<0&&p.x-12<=p.bounds.x))p.dir=-p.dir;
   p.gesture=2;p.last=p.phase_start=millis();
   p.until=p.phase_start+min(1800,max(550,p.period));p.carry=0;
   p.frame=0;queue_draw(area);schedule(1);
 }else idle(p.pause?0:2000);
 return 1;
}
static void closed(void *w,void *u) {
 (void)w;(void)u;disarm_grab();if(speech_timer){remove_timeout(speech_timer);speech_timer=0;}if(speech_win){destroy(speech_win);speech_win=NULL;}speech_open=0;free(line_text);line_text=NULL;if(p.timer){remove_timeout(p.timer);p.timer=0;}main_quit();
}
const char *orp_pet_run(const char *name, const unsigned char *png, unsigned long len,
    int w,int h,int cols,int n,int period,int step,int idle_frame,int gs,int gc,uintptr_t handle) {
 speaker=handle;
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
 speech_win=window_new(1);speech_btn=button_new("");speech_label=bin_child(speech_btn);
 if(!speech_win||!speech_btn||!speech_label){unref(sheet);return "Cannot create the local speech surface";}
 title(speech_win,"OrbitRun Pet Speech");window_focus(speech_win,0);keep_above(speech_win,1);skip_taskbar(speech_win,1);
 set_resizable(speech_win,0);label_wrap(speech_label,1);max_width_chars(speech_label,24);add(speech_win,speech_btn);
 signal_connect(speech_btn,"clicked",(void(*)(void))speech_clicked,NULL,NULL,0);
 signal_connect(speech_win,"size-allocate",(void(*)(void))speech_alloc,NULL,NULL,0);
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
 signal_connect(area,"grab-broken-event",(void(*)(void))grab_broken,NULL,NULL,0);
 signal_connect(win,"destroy",(void(*)(void))closed,NULL,NULL,0);
 int range=max(1,p.bounds.width-p.w-32);
 position(p.bounds.x+16+((unsigned)getpid()*79u)%(unsigned)range,p.bounds.y+p.bounds.height-p.h-4);
 show(win);idle(400);main_loop();unref(sheet);sheet=NULL;return NULL;
}
