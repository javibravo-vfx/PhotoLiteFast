package main

import "testing"

func TestContactGrid(t *testing.T) {
	for _,s:=range [][2]int{{1000,600},{600,900},{720,400}} {
		for n:=1;n<=contactPageSize;n++ {
			a:=contactGrid(s[0],s[1],n,8)
			if len(a)!=n {t.Fatal("missing tiles")}
			for i,b:=range a {
				if b.X<0 || b.Y<0 || b.X+b.W>s[0] || b.Y+b.H>s[1] || b.W<=0 || b.H<=0 {t.Fatal(b)}
				for _,c:=range a[:i] {if b.X<c.X+c.W && c.X<b.X+b.W && b.Y<c.Y+c.H && c.Y<b.Y+b.H {t.Fatal("overlap")}}
			}
		}
	}
}
func TestContactPages(t *testing.T) {
	if contactPageCount(25)!=3 {t.Fatal("pages")}
	a,b:=contactPageBounds(25,2)
	if a!=24 || b!=25 {t.Fatal(a,b)}
	a,b=contactPageBounds(25,99)
	if a!=24 || b!=25 {t.Fatal(a,b)}
}

func TestContactToolbar(t *testing.T) {
	for w:=690;w<=2560;w+=5 {
		for _,pano:=range []bool{false,true} {
			base:=makeViewerLayout(w,true,false,pano)
			v:=makeViewerLayout(w,true,false,pano,true)
			if v.topH!=base.topH || v.contact.w!=29 || v.layer.x+v.layer.w>v.contact.x || v.contact.x+v.contact.w>v.review.x {t.Fatalf("contact toolbar overlaps at %d",w)}
		}
	}
}
