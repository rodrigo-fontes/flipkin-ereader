package main
import("testing";"image";"image/draw";"image/png";"os";"path/filepath"; resize "golang.org/x/image/draw")
func TestUX6(t *testing.T) {
 style,e:=newTypography();if e!=nil{t.Fatal(e)}
 read:=func(path string)image.Image{
  f,e:=os.Open(filepath.Join("../../../../revisao-wing/desenho",path));if e!=nil{t.Fatal(e)}
  defer f.Close()
  im,e:=png.Decode(f);if e!=nil{t.Fatal(e)};return im
 }
 save:=func(name string,im image.Image){
  f,e:=os.Create("../quadros-ux6/"+name+".png");if e!=nil{t.Fatal(e)}
  defer f.Close();if e:=png.Encode(f,im);e!=nil{t.Fatal(e)}
 }
 compare:=image.NewGray(image.Rect(0,0,1264,560))
 render:=func(i int,name string,im image.Image){
  ref:=read("png/"+name+".png")
  if im.Bounds()!=ref.Bounds(){t.Fatal(im.Bounds())}
  save(name,im)
  for k,v:=range []image.Image{ref,im}{
   x:=(i*2+k)*210
   resize.ApproxBiLinear.Scale(compare,image.Rect(x,0,x+210,280),v,v.Bounds(),draw.Src,nil)
  }
 }
 r:=reader{style:style,language:"pt",labels:translations["pt"],book:&book{title:"A hora da estrela"},pages:[]page{{},{progress:2600},{},{}},current:1}
 data:=petPresentation{Name:"Pipoca",Date:"2026-12-18"}
 art:=func(name string)*image.Gray{
  out:=blank();im:=read("assets/pet-exemplo-"+name+".png")
  resize.NearestNeighbor.Scale(out,image.Rect(232,396,1032,1009),im,im.Bounds(),draw.Over,nil);return out
 }
 render(0,"27-descanso-pet-sem-dados",r.paintPetRest(art("ler"),&data,"",true))
 mins,days,pct:=756,23,6400
 data.Health="bem";data.Total=petReadingStats{Minutes:&mins,Days:&days};data.Progress=&pct
 render(1,"28-descanso-pet-sem-livro",r.paintPetRest(art("dormindo"),&data,"",false))
 r.deviceOptions.Dark=true
 r.shelf=&shelf{}
 ref:=read("png/29-modo-escuro-biblioteca.png")
 for i,title:=range []string{"A hora da estrela","Dom Casmurro","Grande sertão: veredas","Memórias póstumas","Noites brancas","O cortiço","Mais"} {
  b:=shelfBook{title:title,author:"Autor",pages:4,savedPage:-1,positionKnown:true}
  if i==0{ b.savedPage=1;b.progress=2600 }
  if i<6 {box:=shelfSlotCover(shelfSlot(i));b.slotCover=image.NewGray(image.Rectangle{Max:box.Size()});draw.Draw(b.slotCover,b.slotCover.Bounds(),ref,box.Min,draw.Src)}
  r.shelf.books=append(r.shelf.books,b)
 }
 render(2,"29-modo-escuro-biblioteca",r.displayFrame(r.shelfCanvas(shelfReady)))
 save("comparacao",compare.SubImage(image.Rect(0,0,1260,280)))
}
