// Build for .NET Framework 4.6.2+ / x64. The profile belongs to this program.
// No credentials, session headers, or cookies are read by the application.
using System;
using System.IO;
using System.Drawing;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading.Tasks;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

sealed class JavDBWindow : Form {
    static readonly bool English=Environment.GetEnvironmentVariable("LM_UI")=="en";
    readonly WebView2 view = new WebView2();
    readonly Button done = new Button();
    readonly Label site = new Label();
    CoreWebView2 core;
    CoreWebView2Environment env;
    bool interactive, closing;
    TaskCompletionSource<string> userAction, pending;
    string wanted;
    ulong current;
    static readonly Regex Detail = new Regex(@"^/v/[a-zA-Z0-9]+/?$");
    static readonly Regex Query = new Regex(@"^\?q=[A-Za-z0-9_-]{2,80}&f=all$");
    static bool Trusted(Uri u) {
        return u!=null && u.Scheme=="https" && u.IsDefaultPort && u.UserInfo=="" &&
            (u.Host=="javdb.com" || u.Host=="www.javdb.com");
    }
    static bool Lookup(Uri u) {
        return Trusted(u) && (Detail.IsMatch(u.AbsolutePath) ||
            (u.AbsolutePath=="/search" && Query.IsMatch(u.Query)));
    }
    static Uri Url(string s) { Uri u;return Uri.TryCreate(s,UriKind.Absolute,out u)?u:null; }
    static string Denial(Uri u) {
        if(!Trusted(u)) return "redirect";
        string p=u.AbsolutePath.ToLowerInvariant();
        if(p.Contains("login") || p.Contains("sign_in") || p.Contains("signin") || p.Contains("sign-in") || p.Contains("/auth/"))return "login";
        if(p.Contains("verify")||p.Contains("captcha")||p.Contains("challenge")||p.Contains("validation"))return "verify";
        return "redirect";
    }
    JavDBWindow() {
        Text=English?"LocalMedia | JavDB sign-in":"本地影音 LocalMedia | JavDB 本机登录";
        StartPosition=FormStartPosition.CenterScreen;
        Size=new Size(1080,780); MinimumSize=new Size(740,480);
        Font=new Font("Microsoft YaHei UI",10);
        ShowInTaskbar=false;Opacity=0;
        var top=new Panel {Dock=DockStyle.Top,Height=64,Padding=new Padding(10)};
        site.Dock=DockStyle.Fill;site.TextAlign=ContentAlignment.MiddleLeft;
        done.Text=English?"Done · Use this session":"已完成，启用此窗口的登录状态";done.Dock=DockStyle.Right;done.Width=248;
        top.Controls.Add(site);top.Controls.Add(done);
        view.Dock=DockStyle.Fill;Controls.Add(view);Controls.Add(top);
        done.Click+=delegate {if(interactive&&Trusted(Url(core.Source)))CompleteLogin("enabled");};
        FormClosing+=(o,e)=>{if(!closing&&e.CloseReason==CloseReason.UserClosing){e.Cancel=true;if(interactive)CompleteLogin("cancel");}};
        Shown+=async delegate { Hide();try{await Run();}catch{Reply("unavailable");}finally{closing=true;Close();} };
    }
    void CompleteLogin(string state){
        var op=userAction;
        if(op==null)return;
        userAction=null;interactive=false;done.Enabled=false;
        Hide();ShowInTaskbar=false;core.Stop();
        op.TrySetResult(state);
    }
    void Finish(string value) {
        var op=pending;if(op==null)return;
        pending=null;op.TrySetResult(value);
    }
    static void Reply(string s){Console.Out.WriteLine(s);Console.Out.Flush();}
    async Task Run() {
        var bin=Directory.GetParent(AppDomain.CurrentDomain.BaseDirectory.TrimEnd(Path.DirectorySeparatorChar)).FullName;
        var profile=Path.Combine(bin,"本机资料","JavDB浏览器");
        Directory.CreateDirectory(profile);
        if((File.GetAttributes(profile)&FileAttributes.ReparsePoint)!=0)throw new IOException();
        env=await CoreWebView2Environment.CreateAsync(null,profile);
        await view.EnsureCoreWebView2Async(env);
        core=view.CoreWebView2;
        var cfg=core.Settings;
        cfg.IsPasswordAutosaveEnabled=false;cfg.IsGeneralAutofillEnabled=false;
        cfg.AreDevToolsEnabled=false;cfg.AreHostObjectsAllowed=false;cfg.IsWebMessageEnabled=false;
        cfg.AreDefaultContextMenusEnabled=false;cfg.IsBuiltInErrorPageEnabled=false;
        core.NewWindowRequested+=(o,e)=>{e.Handled=true;if(interactive&&Trusted(Url(e.Uri)))core.Navigate(e.Uri);};
        core.DownloadStarting+=(o,e)=>{e.Cancel=true;};
        core.PermissionRequested+=(o,e)=>{e.State=CoreWebView2PermissionState.Deny;};
        core.NavigationStarting+=(o,e)=>{
            var u=Url(e.Uri);
            if(interactive) {
                if(!Trusted(u)){e.Cancel=true;return;}
                site.Text=(English?"Sign in, then click Done.\n":"请在站内登录，完成后点右侧按钮。\n")+u.GetLeftPart(UriPartial.Authority);
                done.Enabled=false;return;
            }
            if(pending==null){e.Cancel=true;return;}
            if(!Lookup(u)){e.Cancel=true;Finish(Denial(u));return;}
            if(!e.IsRedirected && e.Uri!=wanted){e.Cancel=true;return;}
            current=e.NavigationId;
        };
        core.NavigationCompleted+=Loaded;
        core.AddWebResourceRequestedFilter("*",CoreWebView2WebResourceContext.All);
        core.WebResourceRequested+=(o,e)=>{
            if(!interactive && (e.ResourceContext!=CoreWebView2WebResourceContext.Document||!Lookup(Url(e.Request.Uri))))
                e.Response=env.CreateWebResourceResponse(null,403,"Blocked","");
        };
        while(true) {
            var cmd=await Task.Run(()=>Console.In.ReadLine());
            if(cmd==null||cmd=="quit")break;
            if(cmd=="clear"){
                core.Stop();
                await core.Profile.ClearBrowsingDataAsync();
                Reply("cleared");continue;
            }
            if(cmd=="login") {
                interactive=true;
                var login=userAction=new TaskCompletionSource<string>(TaskCreationOptions.RunContinuationsAsynchronously);
                site.Text=English?"Opening https://javdb.com":"正在打开 https://javdb.com";done.Enabled=false;
                cfg.IsScriptEnabled=true;cfg.AreDefaultScriptDialogsEnabled=true;
                ShowInTaskbar=true;Opacity=1;Show();Activate();
                core.Navigate("https://javdb.com/");
                Reply(await login.Task);continue;
            }
            if(!Lookup(Url(cmd))){Reply("invalid");continue;}
            cfg.IsScriptEnabled=false;cfg.AreDefaultScriptDialogsEnabled=false;
            wanted=cmd;current=0;
            var op=pending=new TaskCompletionSource<string>(TaskCreationOptions.RunContinuationsAsynchronously);
            core.Navigate(cmd);
            if(await Task.WhenAny(op.Task,Task.Delay(23000))!=op.Task){Finish("timeout");core.Stop();}
            Reply(await op.Task);
        }
    }
    async void Loaded(object s,CoreWebView2NavigationCompletedEventArgs e) {
        if(interactive){done.Enabled=e.IsSuccess&&e.HttpStatusCode==200&&Trusted(Url(core.Source));return;}
        var op=pending;
        if(op==null||current!=e.NavigationId)return;
        try{
            var u=Url(core.Source);
            if(!Lookup(u)){Finish(Denial(u));return;}
            if(e.HttpStatusCode!=200||!e.IsSuccess){Finish("http\t"+e.HttpStatusCode);return;}
            // Project only the results and metadata already used by the Go parser.
            // No script runs on sign-in pages, or during interactive browsing.
            string json=await core.ExecuteScriptAsync(@"(()=>{
              if(!['javdb.com','www.javdb.com'].includes(location.hostname) || location.protocol!=='https:' ||
                 !(location.pathname==='/search'||/^\/v\/[a-zA-Z0-9]+\/?$/.test(location.pathname)))return 'redirect';
              if(document.querySelector('input[type=password]'))return 'login';
              if(/captcha|please verify|just a moment|verify you are human|人机验证|人機驗證/i.test(document.title))return 'verify';
              const nodes=document.querySelectorAll('title,h2,.panel-block,.origin-title,.original-title,img.video-cover,a[href^=""/v/""],a[href^=""https://javdb.com/v/""]');
              let out=document.documentElement.lang==='ja'?'<html lang=""ja"">':'<html>';
              for(const node of nodes){
                const n=node.cloneNode(true);
                for(const a of n.querySelectorAll('script,style,input,textarea,form,iframe,button,object'))a.remove();
                for(const a of [n,...n.querySelectorAll('*')])for(const f of [...a.attributes])
                   if(!['class','href','title','src','data-src','data-original'].includes(f.name))a.removeAttribute(f.name);
                out+=n.outerHTML;if(out.length>2500000)return 'large';
              }
              return out+'</html>';
            })()");
            if(op!=pending||current!=e.NavigationId)return;
            if(core.Source!=u.AbsoluteUri||json==null||json.Length>8500000){Finish("invalid");return;}
            Finish("ok\t"+u.AbsolutePath.TrimEnd('/')+"\t"+json);
        }catch{if(op==pending)Finish("unavailable");}
    }
    [STAThread] static void Main(){
        Console.SetIn(new StreamReader(Console.OpenStandardInput(),new UTF8Encoding(false)));Console.SetOut(new StreamWriter(Console.OpenStandardOutput(),new UTF8Encoding(false)){AutoFlush=true});
        Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
        Application.Run(new JavDBWindow());
    }
}
