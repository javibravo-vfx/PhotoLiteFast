package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const updateRepo = "javibravo-vfx/PhotoLiteFast"
const updateAPI = "https://api.github.com/repos/"+updateRepo+"/releases/latest"
const updateMaxZIP int64 = 128<<20
const updateMaxExpanded uint64 = 256<<20
var updateVersionPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)
var updateDLLPattern = regexp.MustCompile(`(?i)^(OpenEXRCore|Imath)[a-z0-9_.-]*\.dll$`)


type updateAsset struct {
	Name string `json:"name"`
	URL string `json:"browser_download_url"`
	Digest string `json:"digest"`
	Size int64 `json:"size"`
}
type updateRelease struct {
	Tag string `json:"tag_name"`
	Body string `json:"body"`
	Draft bool `json:"draft"`
	Prerelease bool `json:"prerelease"`
	Assets []updateAsset `json:"assets"`
}
type updateOffer struct {Version,Notes string; Asset updateAsset}

func updateVersion(s string) ([3]int,bool) {
	var v [3]int
	m:=updateVersionPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m==nil {return v,false}
	for i:=range v {v[i],_=strconv.Atoi(m[i+1]);if v[i]>65535{return v,false}}
	return v,true
}
func newerUpdate(installed,offered string) bool {
	a,ok:=updateVersion(installed);b,valid:=updateVersion(offered)
	if !ok||!valid{return false}
	for i:=range a {if b[i]!=a[i] {return b[i]>a[i]}}
	return false
}
func updateDigest(s string) bool {
	if !strings.HasPrefix(s,"sha256:") || len(s)!=71 {return false}
	_,e:=hex.DecodeString(s[7:]);return e==nil
}
func chooseUpdate(r updateRelease,installed string) (*updateOffer,error) {
	if r.Draft||r.Prerelease||!newerUpdate(installed,r.Tag){return nil,nil}
	version:=strings.TrimPrefix(r.Tag,"v")
	name:="PhotoLiteFast_"+version+"_Windows_x64_Portable.zip"
	expected:="https://github.com/"+updateRepo+"/releases/download/v"+version+"/"+name
	for _,a:=range r.Assets {
		if a.Name!=name {continue}
		if a.URL!=expected||!updateDigest(a.Digest)||a.Size<=0||a.Size>updateMaxZIP {return nil,errors.New("release asset has invalid URL, size or SHA-256")}
		return &updateOffer{version,r.Body,a},nil
	}
	return nil,errors.New("official portable ZIP missing from release")
}
func allowedUpdateURL(u *url.URL) bool {
	if u==nil||u.Scheme!="https"||u.User!=nil||u.Port()!="" {return false}
	switch u.Hostname() {
	case "api.github.com","github.com","release-assets.githubusercontent.com","objects.githubusercontent.com":return true
	}
	return false
}
func updateClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout:timeout,CheckRedirect:func(r *http.Request,via []*http.Request) error {
		if len(via)>=5||!allowedUpdateURL(r.URL){return errors.New("unexpected update redirect")}
		return nil
	}}
}
func updateGET(client *http.Client,address string) (*http.Response,error) {
	r,e:=http.NewRequest("GET",address,nil);if e!=nil{return nil,e}
	if !allowedUpdateURL(r.URL){return nil,errors.New("invalid update URL")}
	r.Header.Set("User-Agent","PhotoLiteFast-Updater")
	if address==updateAPI {r.Header.Set("Accept","application/vnd.github+json")}
	resp,e:=client.Do(r);if e!=nil{return nil,e}
	if resp.StatusCode!=http.StatusOK {resp.Body.Close();return nil,fmt.Errorf("GitHub returned HTTP %d",resp.StatusCode)}
	return resp,nil
}
func fetchUpdate(installed string) (*updateOffer,error) {
	resp,e:=updateGET(updateClient(15*time.Second),updateAPI);if e!=nil{return nil,e}
	defer resp.Body.Close()
	b,e:=io.ReadAll(io.LimitReader(resp.Body,(1<<20)+1));if e!=nil{return nil,e}
	if len(b)>1<<20{return nil,errors.New("release metadata too large")}
	var r updateRelease
	if e=json.Unmarshal(b,&r);e!=nil{return nil,e}
	return chooseUpdate(r,installed)
}
func downloadUpdate(a updateAsset,dst string) error {
	resp,e:=updateGET(updateClient(3*time.Minute),a.URL);if e!=nil{return e}
	defer resp.Body.Close()
	f,e:=os.OpenFile(dst,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if e!=nil{return e}
	h:=sha256.New()
	n,e:=io.Copy(io.MultiWriter(f,h),io.LimitReader(resp.Body,a.Size+1))
	c:=f.Close();if e!=nil{return e};if c!=nil{return c}
	if n!=a.Size||!strings.EqualFold("sha256:"+hex.EncodeToString(h.Sum(nil)),a.Digest){return errors.New("download size or SHA-256 mismatch")}
	return nil
}
func verifyUpdateZIP(file,digest string) error {
	if !updateDigest(digest){return errors.New("invalid expected SHA-256")}
	f,e:=os.Open(file);if e!=nil{return e};defer f.Close()
	h:=sha256.New();n,e:=io.Copy(h,io.LimitReader(f,updateMaxZIP+1))
	if e!=nil{return e}
	if n>updateMaxZIP||!strings.EqualFold("sha256:"+hex.EncodeToString(h.Sum(nil)),digest){return errors.New("ZIP SHA-256 mismatch")}
	return nil
}
// Only paths owned by the official portable package may be replaced. No
// settings, reviews, arbitrary files, symlinks, absolute paths or ZIP traversal.
func updatePackagePath(name string) (string,bool) {
	if !strings.HasPrefix(name,"PhotoLiteFast/"){return "",false}
	p:=strings.TrimPrefix(name,"PhotoLiteFast/")
	switch p {case "PhotoLiteFast.exe","README.txt","ACES-LICENSE.txt","PORTABLE.txt":return p,true}
	if updateDLLPattern.MatchString(p){return p,true}
	switch p {case "licenses/OpenEXR-LICENSE.md","licenses/OpenEXR-PATENTS.txt","licenses/libdeflate-LICENSE.txt","licenses/OpenJPH-LICENSE.txt","licenses/zstd-LICENSE.txt","licenses/Imath-LICENSE.txt":return p,true}
	return "",false
}
func extractUpdateZIP(file,dest string) ([]string,error) {
	z,e:=zip.OpenReader(file);if e!=nil{return nil,e};defer z.Close()
	if len(z.File)>100{return nil,errors.New("too many package entries")}
	seen:=map[string]bool{};var paths []string;var total uint64;core:=false
	for _,f:=range z.File {
		if f.FileInfo().IsDir()&&(f.Name=="PhotoLiteFast/"||f.Name=="PhotoLiteFast/licenses/"){continue}
		p,ok:=updatePackagePath(f.Name)
		if !ok||!f.Mode().IsRegular()||seen[strings.ToLower(p)]{return nil,fmt.Errorf("invalid package entry %q",f.Name)}
		seen[strings.ToLower(p)]=true
		if f.UncompressedSize64>updateMaxExpanded-total||f.UncompressedSize64==0{return nil,errors.New("invalid package size")}
		total+=f.UncompressedSize64
		if strings.HasPrefix(p,"OpenEXRCore")&&strings.HasSuffix(p,".dll"){core=true}
		paths=append(paths,p)
	}
	if !seen["photolitefast.exe"]||!seen["readme.txt"]||!seen["portable.txt"]||!seen["aces-license.txt"]||!core||!seen["licenses/openexr-license.md"]{return nil,errors.New("incomplete portable package")}
	if e=os.Mkdir(dest,0700);e!=nil{return nil,e}
	for _,f:=range z.File {
		if f.FileInfo().IsDir(){continue}
		p,_:=updatePackagePath(f.Name)
		target:=filepath.Join(dest,filepath.FromSlash(p))
		if e=os.MkdirAll(filepath.Dir(target),0700);e!=nil{return nil,e}
		in,er:=f.Open();if er!=nil{return nil,er}
		out,er:=os.OpenFile(target,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
		if er!=nil{in.Close();return nil,er}
		n,er:=io.Copy(out,io.LimitReader(in,int64(f.UncompressedSize64)+1))
		ce:=out.Close();in.Close()
		if er!=nil{return nil,er};if ce!=nil{return nil,ce}
		if n!=int64(f.UncompressedSize64){return nil,errors.New("invalid extracted length")}
	}
	// Replace the executable last.
	sort.Slice(paths,func(i,j int)bool{
		if paths[i]=="PhotoLiteFast.exe"{return false};if paths[j]=="PhotoLiteFast.exe"{return true};return paths[i]<paths[j]
	})
	return paths,nil
}
type updateMove struct {rel string; old,installed bool}
func rollbackUpdate(dest,backup string,moves []updateMove) error {
	var failures []error
	for i:=len(moves)-1;i>=0;i-- {
		m:=moves[i];p:=filepath.Join(dest,filepath.FromSlash(m.rel));b:=filepath.Join(backup,filepath.FromSlash(m.rel))
		if m.installed {if e:=os.Remove(p);e!=nil&&!os.IsNotExist(e){failures=append(failures,e);continue}}
		if m.old {if e:=os.Rename(b,p);e!=nil{failures=append(failures,e)}}
	}
	return errors.Join(failures...)
}
// Preflight all destinations before moving a single file, then keep a backup
// of every replaced package file. Unrelated files are never enumerated/deleted.
func installUpdateFiles(dest,source,backup string,paths []string,validate func(string)error) ([]updateMove,error) {
	for _,rel:=range paths {
		if _,ok:=updatePackagePath("PhotoLiteFast/"+rel);!ok{return nil,errors.New("unexpected install path")}
		p:=filepath.Join(dest,filepath.FromSlash(rel))
		if e:=validate(filepath.Dir(p));e!=nil{return nil,e}
		if e:=validate(p);e!=nil{return nil,e}
		if st,e:=os.Lstat(p);e==nil&&!st.Mode().IsRegular(){return nil,errors.New("destination is not a regular file") }else if e!=nil&&!os.IsNotExist(e){return nil,e}
		if st,e:=os.Lstat(filepath.Dir(p));e==nil&&!st.IsDir(){return nil,errors.New("destination parent is not a directory")}else if e!=nil&&!os.IsNotExist(e){return nil,e}
	}
	if e:=os.Mkdir(backup,0700);e!=nil{return nil,e}
	var moves []updateMove
	fail:=func(e error)([]updateMove,error){
		return nil,errors.Join(e,rollbackUpdate(dest,backup,moves))
	}
	for _,rel:=range paths {
		p:=filepath.Join(dest,filepath.FromSlash(rel));b:=filepath.Join(backup,filepath.FromSlash(rel));s:=filepath.Join(source,filepath.FromSlash(rel))
		if e:=os.MkdirAll(filepath.Dir(b),0700);e!=nil{return fail(e)}
		if e:=os.MkdirAll(filepath.Dir(p),0700);e!=nil{return fail(e)}
		m:=updateMove{rel:rel}
		if _,e:=os.Lstat(p);e==nil {
			if e=os.Rename(p,b);e!=nil{return fail(e)}
			m.old=true
		} else if !os.IsNotExist(e){return fail(e)}
		moves=append(moves,m)
		if e:=os.Rename(s,p);e!=nil{return fail(e)}
		moves[len(moves)-1].installed=true
	}
	return moves,nil
}
