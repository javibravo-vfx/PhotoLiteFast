package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)
func TestUpdateVersion(t *testing.T) {
	for _,x:=range [][2]string{{"0.39.0","v0.40.0"},{"0.9.0","v0.10.0"},{"0.40.0","v1.0.0"}}{if !newerUpdate(x[0],x[1]){t.Fatal(x)}}
	for _,x:=range [][2]string{{"0.39.0","v0.39.0"},{"0.39.0","v0.38.0"},{"0.39.0","v0.40.0-beta"},{"0.39.0","v0.040.0"},{"0.39.0","v65536.0.0"}}{if newerUpdate(x[0],x[1]){t.Fatal(x)}}
}
func TestUpdateOffer(t *testing.T) {
	name:="PhotoLiteFast_0.40.0_Windows_x64_Portable.zip"
	a:=updateAsset{Name:name,URL:"https://github.com/"+updateRepo+"/releases/download/v0.40.0/"+name,Digest:"sha256:"+strings.Repeat("a",64),Size:100}
	r:=updateRelease{Tag:"v0.40.0",Assets:[]updateAsset{a}}
	if offer,e:=chooseUpdate(r,"0.39.0");e!=nil||offer==nil||offer.Version!="0.40.0"{t.Fatal(offer,e)}
	r.Prerelease=true
	if offer,e:=chooseUpdate(r,"0.39.0");e!=nil||offer!=nil{t.Fatal("accepted prerelease")}
	r.Prerelease=false
	r.Assets[0].URL="https://example.com/"+name
	if _,e:=chooseUpdate(r,"0.39.0");e==nil{t.Fatal("accepted untrusted URL")}
	r.Assets[0]=a;r.Assets[0].Digest=""
	if _,e:=chooseUpdate(r,"0.39.0");e==nil{t.Fatal("accepted missing digest")}
}
func fixtureUpdateZIP(t *testing.T, extra string) string {
	t.Helper()
	p:=filepath.Join(t.TempDir(),"test.zip")
	f,e:=os.Create(p);if e!=nil{t.Fatal(e)}
	z:=zip.NewWriter(f)
	names:=[]string{"PhotoLiteFast.exe","README.txt","PORTABLE.txt","ACES-LICENSE.txt","OpenEXRCore_test.dll","licenses/OpenEXR-LICENSE.md"}
	if extra!=""{names=append(names,extra)}
	for _,n:=range names{w,e:=z.Create("PhotoLiteFast/"+n);if e!=nil{t.Fatal(e)};if _,e=w.Write([]byte("test "+n));e!=nil{t.Fatal(e)}}
	if e=z.Close();e!=nil{t.Fatal(e)};if e=f.Close();e!=nil{t.Fatal(e)}
	return p
}
func TestUpdateZIPValidation(t *testing.T) {
	for _,bad:=range []string{"../outside.exe","licenses/../../outside.exe","PhotoLiteFast.window.json","malicious.dll","readme.txt","licenses/evil.exe","C:/bad.txt","licenses/CON.txt:evil"} {
		if _,e:=extractUpdateZIP(fixtureUpdateZIP(t,bad),filepath.Join(t.TempDir(),"new"));e==nil{t.Fatalf("accepted %q",bad)}
	}
	p:=fixtureUpdateZIP(t,"")
	b,e:=os.ReadFile(p);if e!=nil{t.Fatal(e)}
	digest:=fmt.Sprintf("sha256:%x",sha256.Sum256(b))
	if e=verifyUpdateZIP(p,digest);e!=nil{t.Fatal(e)}
	if e=verifyUpdateZIP(p,"sha256:"+strings.Repeat("0",64));e==nil{t.Fatal("accepted wrong digest")}
	paths,e:=extractUpdateZIP(p,filepath.Join(t.TempDir(),"new"));if e!=nil{t.Fatal(e)}
	if len(paths)!=6||paths[len(paths)-1]!="PhotoLiteFast.exe"{t.Fatal(paths)}
}
func TestUpdateInstallAndRollback(t *testing.T) {
	base:=t.TempDir()
	dest,src,backup:=filepath.Join(base,"app"),filepath.Join(base,"new"),filepath.Join(base,"backup")
	for _,d:=range []string{dest,src}{if e:=os.Mkdir(d,0700);e!=nil{t.Fatal(e)}}
	write:=func(d,p,s string){t.Helper();if e:=os.WriteFile(filepath.Join(d,p),[]byte(s),0600);e!=nil{t.Fatal(e)}}
	read:=func(d,p string)string{t.Helper();b,e:=os.ReadFile(filepath.Join(d,p));if e!=nil{t.Fatal(e)};return string(b)}
	write(dest,"PhotoLiteFast.exe","old");write(dest,"PhotoLiteFast.window.json","settings");write(dest,"README.txt","old notes")
	write(src,"README.txt","new notes")
	validate:=func(string)error{return nil}
	paths:=[]string{"README.txt","PhotoLiteFast.exe"}
	if _,e:=installUpdateFiles(dest,src,backup,paths,validate);e==nil{t.Fatal("missing source should roll back")}
	if read(dest,"README.txt")!="old notes"||read(dest,"PhotoLiteFast.exe")!="old"||read(dest,"PhotoLiteFast.window.json")!="settings"{t.Fatal("rollback changed files")}
	write(src,"README.txt","new notes");write(src,"PhotoLiteFast.exe","new")
	backup=filepath.Join(base,"backup2")
	moves,e:=installUpdateFiles(dest,src,backup,paths,validate);if e!=nil{t.Fatal(e)}
	if read(dest,"PhotoLiteFast.exe")!="new"||read(backup,"PhotoLiteFast.exe")!="old"||read(dest,"PhotoLiteFast.window.json")!="settings"{t.Fatal("incorrect install")}
	if e=rollbackUpdate(dest,backup,moves);e!=nil{t.Fatal(e)}
	if read(dest,"PhotoLiteFast.exe")!="old"||read(dest,"README.txt")!="old notes"{t.Fatal("incorrect rollback")}
}
