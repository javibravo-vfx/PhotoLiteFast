//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const updateDoneMsg = 0x8000+139
const updateTimer = 7
const updateCheckMenu = 20
const updateAutoMenu = 21

type updatePrefs struct {
	Auto bool `json:"automatic_check"`
	Last int64 `json:"last_check_unix"`
}
type updateResult struct {
	offer *updateOffer
	stage string
	err error
	manual,download bool
	prefs *updatePrefs
}
var updaterBusy, updaterDownloading, updaterPrefsReady bool
var updaterBackupCleanupStarted bool
var updaterPrefs updatePrefs
var updaterResults chan updateResult

func updatePrefsPath() string {
	exe,e:=os.Executable();if e!=nil{return ""}
	return filepath.Join(filepath.Dir(exe),"PhotoLiteFast.updates.json")
}
func readUpdatePrefs() updatePrefs {
	var p updatePrefs
	f,e:=os.Open(updatePrefsPath());if e!=nil{return p};defer f.Close()
	b,e:=io.ReadAll(io.LimitReader(f,4097));if e==nil&&len(b)<=4096 {if json.Unmarshal(b,&p)!=nil {return updatePrefs{}}}
	return p
}
func saveUpdatePrefs(p updatePrefs) error {
	path:=updatePrefsPath();if path==""{return errors.New("portable directory unavailable")}
	b,e:=json.MarshalIndent(p,"","  ");if e!=nil{return e}
	f,e:=os.CreateTemp(filepath.Dir(path),".PhotoLiteFast-updates-");if e!=nil{return e}
	name:=f.Name();defer os.Remove(name)
	_,e=f.Write(append(b,'\n'));ce:=f.Close();if e!=nil{return e};if ce!=nil{return ce}
	return os.Rename(name,path)
}
func startUpdateCheck(manual bool) {
	if strings.Contains(releaseVersion,"-pdf.") {if manual {updateMessage("PDF preview: install a newer beta in a separate folder.",0x40)};return}
	if updaterBusy {if manual {setCopyStatus("Update operation already running",true)};return}
	updaterBusy=true
	if updaterResults==nil {updaterResults=make(chan updateResult,1)}
	h,ch:=hwnd,updaterResults
	p,ready:=updaterPrefs,updaterPrefsReady
	if manual {setCopyStatus("Checking GitHub for updates…",false)}
	go func(){
		if !ready {p=readUpdatePrefs()}
		r:=updateResult{manual:manual,prefs:&p}
		if manual || (p.Auto && time.Now().Unix()-p.Last>=86400) {
			r.offer,r.err=fetchUpdate(releaseVersion)
			if r.err==nil {p.Last=time.Now().Unix();if p.Auto { _=saveUpdatePrefs(p) }}
		}
		ch<-r;call(user,"PostMessageW",h,updateDoneMsg,0,0)
	}()
}
func toggleAutomaticUpdates() {
	if strings.Contains(releaseVersion,"-pdf.") {updateMessage("Automatic updates are disabled in the PDF preview.",0x40);return}
	if updaterBusy {setCopyStatus("Wait for the current update check",true);return}
	if !updaterPrefsReady {updaterPrefs=readUpdatePrefs();updaterPrefsReady=true}
	p:=updaterPrefs;p.Auto=!p.Auto
	if e:=saveUpdatePrefs(p);e!=nil{updateMessage("Could not save update preferences: "+e.Error(),0x30);return}
	updaterPrefs=p
	if p.Auto {startUpdateCheck(false)}
}
func appendUpdateMenu(menu uintptr) {
	flags:=uintptr(0)
	if updaterBusy {flags=1}
	call(user,"AppendMenuW",menu,flags,updateCheckMenu,u("Check for updates..."))
	if updaterPrefs.Auto {flags|=8}
	call(user,"AppendMenuW",menu,flags,updateAutoMenu,u("Check for updates automatically"))
}
func updateMessage(s string,style uintptr) uintptr {
	return call(user,"MessageBoxW",hwnd,u(s),u("Photo Lite Fast — Updates"),style)
}
func receiveUpdateResult() {
	if updaterResults==nil{return}
	select {
	case r:=<-updaterResults:
		updaterBusy=false;updaterDownloading=false
		if r.prefs!=nil {updaterPrefs=*r.prefs;updaterPrefsReady=true}
		if r.manual||r.download {setCopyStatus("",false)}
		if r.err!=nil {
			if r.manual||r.download {updateMessage("Update could not be completed.\n\n"+r.err.Error()+"\n\nYour installed files have not been changed.",0x30)}
			return
		}
		if r.download {
			applyPreparedUpdate(r.offer,r.stage);return
		}
		if r.offer==nil {
			if r.manual {updateMessage("You are using the latest stable version ("+strings.TrimSpace(releaseVersion)+").",0x40)}
			return
		}
		notes:=strings.TrimSpace(r.offer.Notes)
		if i:=strings.Index(notes,"## Download");i>=0 {notes=strings.TrimSpace(notes[:i])}
		runes:=[]rune(notes);if len(runes)>1200 {notes=string(runes[:1200])+"…"}
		msg:=fmt.Sprintf("A new stable version is available.\n\nInstalled: %s\nNew: %s\nDownload: %.2f MB\n\n%s\n\nDownload, verify and restart Photo Lite Fast?",strings.TrimSpace(releaseVersion),r.offer.Version,float64(r.offer.Asset.Size)/1e6,notes)
		if updateMessage(msg,0x4|0x40|0x100)==6 {prepareUpdate(r.offer)}
	default:
	}
}
func prepareUpdate(offer *updateOffer) {
	if updaterBusy||offer==nil{return}
	updaterBusy=true;updaterDownloading=true
	h,ch:=hwnd,updaterResults
	setCopyStatus("Downloading and verifying update…",false)
	go func(){
		r:=updateResult{offer:offer,download:true,manual:true}
		exe,e:=os.Executable()
		if e==nil && !strings.EqualFold(filepath.Base(exe),"PhotoLiteFast.exe"){e=errors.New("run PhotoLiteFast.exe from the official extracted portable folder")}
		if e==nil {r.stage,e=os.MkdirTemp(filepath.Dir(exe),".PhotoLiteFast-update-")}
		if e==nil {e=downloadUpdate(offer.Asset,filepath.Join(r.stage,"release.zip"))}
		if e==nil {_,e=extractUpdateZIP(filepath.Join(r.stage,"release.zip"),filepath.Join(r.stage,"new"))}
		if e==nil {e=copyUpdateHelper(exe,filepath.Join(r.stage,"update-helper.exe"))}
		if e!=nil&&r.stage!=""{_ = os.RemoveAll(r.stage);r.stage=""}
		r.err=e;ch<-r;call(user,"PostMessageW",h,updateDoneMsg,0,0)
	}()
}
func copyUpdateHelper(src,dst string) error {
	in,e:=os.Open(src);if e!=nil{return e};defer in.Close()
	out,e:=os.OpenFile(dst,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0700);if e!=nil{return e}
	_,e=io.Copy(out,in);ce:=out.Close();if e!=nil{return e};return ce
}
func applyPreparedUpdate(offer *updateOffer,stage string) {
	cleanup:=func(){_ = os.RemoveAll(stage)}
	if len(pendingDeletes)!=0 || reviewBusy || copyBusy {
		cleanup();updateMessage("Finish current copy, export or delete operations and try again.",0x30);return
	}
	finishInline(true)
	if !closeReviewOK(){cleanup();return}
	// A real inherited process handle cannot be confused with a recycled PID.
	parent,e:=syscall.GetCurrentProcess()
	var waitHandle syscall.Handle
	if e==nil {e=syscall.DuplicateHandle(parent,parent,parent,&waitHandle,0x100000,true,0)}
	if e!=nil {cleanup();updateMessage("Could not prepare restart: "+e.Error(),0x30);return}
	defer syscall.CloseHandle(waitHandle)
	helper:=filepath.Join(stage,"update-helper.exe")
	args:=[]string{"--apply-portable-update",strconv.FormatUint(uint64(waitHandle),10),offer.Asset.Digest,offer.Version,current}
	cmd:=exec.Command(helper,args...)
	cmd.Dir=stage
	cmd.SysProcAttr=&syscall.SysProcAttr{HideWindow:true,AdditionalInheritedHandles:[]syscall.Handle{waitHandle}}
	if e=cmd.Start();e!=nil {cleanup();updateMessage("Could not start update helper: "+e.Error(),0x30);return}
	_ = cmd.Process.Release()
	flushWindowState(hwnd)
	windowStateReady=false
	call(user,"DestroyWindow",hwnd)
}
func safeUpdateDestination(path string) error {
	p,e:=syscall.UTF16PtrFromString(path);if e!=nil{return e}
	attr,e:=syscall.GetFileAttributes(p)
	if e!=nil {
		if os.IsNotExist(e){return nil};return e
	}
	if attr&0x400!=0{return fmt.Errorf("update refuses reparse point: %s",path)}
	return nil
}
func updateHelperMessage(s string) {call(user,"MessageBoxW",0,u(s),u("Photo Lite Fast — Updates"),0x30)}

// This mode runs from a copy of the installed executable. It never creates
// the viewer or opens a network connection. The parent must have exited.
func runPortableUpdate(args []string) {
	if len(args)!=4{return}
	exe,e:=os.Executable();if e!=nil{return}
	stage:=filepath.Dir(exe);dest:=filepath.Dir(stage)
	if filepath.Base(exe)!="update-helper.exe"||!strings.HasPrefix(filepath.Base(stage),".PhotoLiteFast-update-"){return}
	for _,p:=range []string{stage,dest} {if e=safeUpdateDestination(p);e!=nil{updateHelperMessage(e.Error());return}}
	handle,e:=strconv.ParseUint(args[0],10,64);if e!=nil||handle==0{return}
	parent:=syscall.Handle(handle);defer syscall.CloseHandle(parent)
	if !newerUpdate(releaseVersion,args[2])||!updateDigest(args[1]){return}
	if call(kernel,"WaitForSingleObject",uintptr(parent),120000)!=0 {
		updateHelperMessage("The previous viewer did not close. No files were changed.");return
	}
	archive:=filepath.Join(stage,"release.zip")
	if e=verifyUpdateZIP(archive,args[1]);e!=nil {updateHelperMessage(e.Error());return}
	// Re-extract from the verified archive so staged executable/DLL files
	// cannot be substituted accidentally between download and restart.
	source:=filepath.Join(stage,"verified")
	paths,e:=extractUpdateZIP(archive,source);if e!=nil{updateHelperMessage(e.Error());return}
	backup:=filepath.Join(stage,"backup")
	moves,e:=installUpdateFiles(dest,source,backup,paths,safeUpdateDestination)
	if e!=nil {
		updateHelperMessage("Update failed; rollback attempted.\n"+e.Error()+"\nBackup: "+backup)
		restartUpdatedViewer(dest,args[3],"")
		return
	}
	// Keep the current backup for manual recovery. The restarted viewer prunes
	// older completed backups after the helper has exited.
	_ = os.Remove(archive);_ = os.RemoveAll(filepath.Join(stage,"new"));_ = os.RemoveAll(source)
	if e=restartUpdatedViewer(dest,args[3],filepath.Base(stage));e!=nil{
		r:=rollbackUpdate(dest,backup,moves)
		updateHelperMessage(fmt.Sprintf("Could not start the updated viewer.\n%v\nRollback: %v\nBackup: %s",e,r,backup))
		_ = restartUpdatedViewer(dest,args[3],"")
	}
}
func restartUpdatedViewer(dest,imagePath,cleanupStage string) error {
	exe:=filepath.Join(dest,"PhotoLiteFast.exe")
	var args []string
	if cleanupStage!="" {args=append(args,"--updated-from",cleanupStage)}
	if imagePath!=""{args=append(args,imagePath)}
	cmd:=exec.Command(exe,args...);cmd.Dir=dest
	if e:=cmd.Start();e!=nil{return e}
	_ = cmd.Process.Release()
	return nil
}
func cleanupUpdateHelper(stageName string) {
	if filepath.Base(stageName)!=stageName || !updateStagePattern.MatchString(stageName){return}
	exe,e:=os.Executable();if e!=nil{return}
	stage:=filepath.Join(filepath.Dir(exe),stageName)
	if safeUpdateDestination(stage)!=nil{return}
	helper:=filepath.Join(stage,"update-helper.exe")
	// The helper may still be exiting. Keep its backup, then prune older ones.
	for i:=0;i<20;i++ {
		if safeUpdateDestination(helper)!=nil{return}
		if e=os.Remove(helper);e==nil||os.IsNotExist(e){
			_ = pruneCompletedUpdateBackups(filepath.Dir(exe),stageName,safeUpdateDestination)
			return
		}
		time.Sleep(250*time.Millisecond)
	}
}

// Called once from the existing delayed update timer, never during startup
// or on the UI thread. Also migrates accumulated backups from older versions.
func startBackupCleanup() {
	if updaterBackupCleanupStarted {return}
	updaterBackupCleanupStarted=true
	go func(){
		exe,e:=os.Executable();if e!=nil||!strings.EqualFold(filepath.Base(exe),"PhotoLiteFast.exe"){return}
		_ = pruneCompletedUpdateBackups(filepath.Dir(exe),"",safeUpdateDestination)
	}()
}
