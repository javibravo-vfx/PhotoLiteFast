package main

const contactPageSize = 12
const contactThumbLimit = 384

type contactTileBox struct { X,Y,W,H int }

// Grid with equal cells, bounded page size and proportional image fitting.
func contactGrid(w,h,count,gap int) []contactTileBox {
	if count<=0 || w<=0 || h<=0 {return nil}
	cols:=4
	if w<h {cols=3}
	if count<cols {cols=count}
	rows:=(count+cols-1)/cols
	tw:=(w-gap*(cols+1))/cols
	th:=(h-gap*(rows+1))/rows
	if tw<1 || th<1 {return nil}
	out:=make([]contactTileBox,count)
	for i:=range out {out[i]=contactTileBox{gap+(i%cols)*(tw+gap),gap+(i/cols)*(th+gap),tw,th}}
	return out
}

func contactPageCount(count int) int {return (count+contactPageSize-1)/contactPageSize}
func contactPageBounds(count,page int) (int,int) {
	if count<=0 {return 0,0}
	if page<0 {page=0}
	if page>=contactPageCount(count) {page=contactPageCount(count)-1}
	first:=page*contactPageSize
	last:=first+contactPageSize
	if last>count {last=count}
	return first,last
}
