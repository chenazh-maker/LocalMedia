package main
import ("testing";"image";"image/color";"image/jpeg";"bytes";"os";"path/filepath";"fmt")
func Test315(t *testing.T){
 dir:=t.TempDir()
 l:=library(dir,true)
 makePic:=func(w,h int,spine bool,source string)Cover{
  im:=image.NewGray(image.Rect(0,0,w,h))
  for y:=0;y<h;y++{for x:=0;x<w;x++{
    v:=uint8(40+((x/65+y/39)%2)*80)
    if spine&&x>=380&&x<420{v=230}
    im.SetGray(x,y,color.Gray{Y:v})
  }}
  var buf bytes.Buffer
  if e:=jpeg.Encode(&buf,im,&jpeg.Options{Quality:97});e!=nil{t.Fatal(e)}
  c:=Cover{Source:source,CID:"ABC-999",URL:fmt.Sprintf("%s/%d/%v",source,w,spine)}
  if e:=decode(&c,buf.Bytes());e!=nil{t.Fatal(e)}
  c.path=filepath.Join(dir,c.SHA+".jpg")
  if e:=os.WriteFile(c.path,buf.Bytes(),0600);e!=nil{t.Fatal(e)}
  return c
 }
 a:=makePic(800,537,false,"DMM 横图")
 b:=makePic(147,200,false,"DMM 小图")
 c:=makePic(800,537,true,"已有封套")
 d:=makePic(1280,720,false,"NJAV")
 e:=makePic(640,900,false,"原生")
 front:=l.frontCover(a,nil)
 if front.W!=400||front.H!=537||front.ParentSHA!=a.SHA||front.path==a.path||readJacket(a)==nil{t.Fatal("half",front)}
 if v:=l.frontCover(d,nil);v.cropped(){t.Fatal("promo")}
 if v:=l.frontCover(c,nil);v.W<378||v.W>382||v.H!=537{t.Fatal("spine",v)}
 low:=l.frontCover(makePic(400,268,false,"DMM 横图"),nil)
 if !low.cropped()||!(e.rank()>front.rank()&&front.rank()>b.rank()&&b.rank()>low.rank()){t.Fatal("ranking")}
 for _,mode:=range []string{"3","4","13"}{
  l.mode=mode
  item:=&Item{ID:"ABC-999",RefreshArt:mode=="13"}
  l.catalogCovers(item,[]Cover{b,a,d},false)
  crossCheck([]*Item{item})
  if item.cover()==nil||item.cover().SHA!=front.SHA{t.Fatal(mode,item.Note)}
 }
 p:=&changePlan{Item:&Item{ID:"ABC-999",RefreshArt:true,oldJacket:&c},oldArt:c}
 l.catalogCovers(p.Item,nil,false)
 crossCheck([]*Item{p.Item})
 p.selectArt(false)
 if !p.replace||!p.cover().cropped(){t.Fatal("existing",p.artPlan)}
 if err:=changeReport(dir,"preview",[]*changePlan{p});err!=nil{t.Fatal(err)}
 if err:=report(dir,[]*Item{p.Item},"review",l);err!=nil{t.Fatal(err)}
 if err:=coverReport(dir,[]*Item{p.Item},false);err!=nil{t.Fatal(err)}
}
