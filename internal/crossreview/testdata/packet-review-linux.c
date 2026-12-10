// SPDX-License-Identifier: AGPL-3.0-only
// A synthetic reviewer for acceptance, NOT a model or generic process runner.
// One thread, no inherited app files, only stdio. After the kernel filter is
// installed, READ is allowed only on stdin and WRITE only on stdout. No open,
// network, exec, process creation, metadata lookup, writes to files or tools.
#define _GNU_SOURCE
#include <stddef.h>
#include <errno.h>
#include <fcntl.h>
#include <linux/audit.h>
#include <linux/filter.h>
#include <linux/seccomp.h>
#include <sys/prctl.h>
#include <sys/socket.h>
#include <sys/syscall.h>
#include <unistd.h>
#include <string.h>
#if defined(__x86_64__)
#define THIS_ARCH AUDIT_ARCH_X86_64
#elif defined(__aarch64__)
#define THIS_ARCH AUDIT_ARCH_AARCH64
#else
#error unsupported architecture
#endif
#define DENY (SECCOMP_RET_ERRNO | (EPERM & SECCOMP_RET_DATA))
static int confine(void){
 struct sock_filter ins[]={
  BPF_STMT(BPF_LD|BPF_W|BPF_ABS,offsetof(struct seccomp_data,arch)),
  BPF_JUMP(BPF_JMP|BPF_JEQ|BPF_K,THIS_ARCH,1,0), BPF_STMT(BPF_RET|BPF_K,SECCOMP_RET_KILL_PROCESS),
  BPF_STMT(BPF_LD|BPF_W|BPF_ABS,offsetof(struct seccomp_data,nr)),
  BPF_JUMP(BPF_JMP|BPF_JEQ|BPF_K,__NR_read,0,4),
  BPF_STMT(BPF_LD|BPF_W|BPF_ABS,offsetof(struct seccomp_data,args[0])),
  BPF_JUMP(BPF_JMP|BPF_JEQ|BPF_K,STDIN_FILENO,0,1),BPF_STMT(BPF_RET|BPF_K,SECCOMP_RET_ALLOW),BPF_STMT(BPF_RET|BPF_K,DENY),
  BPF_JUMP(BPF_JMP|BPF_JEQ|BPF_K,__NR_write,0,4),
  BPF_STMT(BPF_LD|BPF_W|BPF_ABS,offsetof(struct seccomp_data,args[0])),
  BPF_JUMP(BPF_JMP|BPF_JEQ|BPF_K,STDOUT_FILENO,0,1),BPF_STMT(BPF_RET|BPF_K,SECCOMP_RET_ALLOW),BPF_STMT(BPF_RET|BPF_K,DENY),
  BPF_JUMP(BPF_JMP|BPF_JEQ|BPF_K,__NR_exit,0,1),BPF_STMT(BPF_RET|BPF_K,SECCOMP_RET_ALLOW),
  BPF_JUMP(BPF_JMP|BPF_JEQ|BPF_K,__NR_exit_group,0,1),BPF_STMT(BPF_RET|BPF_K,SECCOMP_RET_ALLOW),
  BPF_STMT(BPF_RET|BPF_K,DENY)};
 struct sock_fprog p={.len=(unsigned short)(sizeof(ins)/sizeof(ins[0])),.filter=ins};
 return prctl(PR_SET_NO_NEW_PRIVS,1,0,0,0)||prctl(PR_SET_SECCOMP,SECCOMP_MODE_FILTER,&p);
}
int main(void){
 char buf[49152];size_t used=0;if(confine())return 10;
 if(open("do-not-read.txt",O_RDONLY)!=-1||errno!=EPERM)return 11;
 if(open("do-not-write.txt",O_WRONLY|O_CREAT,0600)!=-1||errno!=EPERM)return 12;
 if(socket(AF_INET,SOCK_STREAM,0)!=-1||errno!=EPERM)return 13;
 while(used<sizeof(buf)-1){ssize_t n=read(0,buf+used,sizeof(buf)-1-used);if(n<0)return 14;if(!n)break;used+=(size_t)n;}buf[used]=0;
 if(!strstr(buf,"counter.go")||!strstr(buf,"const Limit = 4")||strstr(buf,"untouched comment")||strstr(buf,"unsent change")||strstr(buf,"untracked never"))return 15;
 static const char msg[]="packet-only; repository-read=denied; file-write=denied; network=denied\n";return write(1,msg,sizeof(msg)-1)==sizeof(msg)-1?0:16;
}
