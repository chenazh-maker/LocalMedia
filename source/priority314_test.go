package main
import "testing"
func Test314Ranking(t *testing.T){
 pics:=[]Cover{{W:1032,H:1472,SHA:"hp"},{W:800,H:537,SHA:"hw"},{W:147,H:200,SHA:"lp"},{W:300,H:215,SHA:"lw"}}
 for i,a:=range pics{for j,b:=range pics{if i==j{continue}
  want:="A";if i>j{want="B"}
  pick,_,_:=recommend(a,b,quality{KB:174,Edge:583},quality{KB:13.2,Edge:526})
  if want!=pick{t.Fatalf("%v %v %v",i,j,pick)}
 }}
 for _,k:=range []int{0,2}{
  p:=changePlan{Item:&Item{A:pics[1],Selected:"A",RefreshArt:true},oldArt:pics[k]}
  p.selectArt(false)
  if p.replace!=(k==2){t.Fatal("upgrade",k)}
 }
}
func Test314NJAV(t *testing.T){
 id:="TST-999"
 page:=extraAddress("NJAV",id)
 body:=`<title>TST-999 旅の記録 - NJAV</title><script type="application/ld+json">{"@type":"VideoObject","name":"TST-999 旅の記録","actor":[{"name":"Example"}],"datePublished":"2007-05-21","thumbnailUrl":"https://static.javcdn.vip/images/tst-999/thumb_h.webp"}</script>`
 m,u,e:=parseNJAV(id,page,body)
 if e!=nil||m.Original!="旅の記録"||len(m.Actors)!=1||m.Date!="2007-05-21"||u!=njCover(id)||!catalogPage(id,page)||siteName(page)!="NJAV"{t.Fatal(m,u,e)}
 if _,_,e:=parseNJAV(id,page,`<title>TST-9990 旅の記録</title>`);e==nil{t.Fatal("wrong ID")}
 if _,e:=catalogURL("NJAV","https://example.org/x.jpg");e==nil{t.Fatal("untrusted image")}
}
