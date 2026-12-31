// UTF-8 input encoded as Base64. Output is the JSON string from WebView2 or a status code.
// The profile, process and pipes are independent of the JavDB login window.
using System;
using System.IO;
using System.Text;
using System.Windows.Forms;
using System.Threading.Tasks;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

sealed class GoogleWindow : Form {
    readonly WebView2 view = new WebView2();
    CoreWebView2 w;
    string failure;
    bool loaded;
    ulong nav;
    static bool Allowed(string address) {
        Uri u;
        return Uri.TryCreate(address,UriKind.Absolute,out u) && u.Scheme=="https" &&
            u.Host=="translate.google.com" && u.IsDefaultPort && u.UserInfo=="" && u.AbsolutePath=="/";
    }
    static readonly bool English=Environment.GetEnvironmentVariable("LM_TRANSLATE")=="en";
    GoogleWindow() {
        Width=1190; Height=780; ShowInTaskbar=false; Opacity=0;
        Text=Environment.GetEnvironmentVariable("LM_UI")=="en"?"LocalMedia | Google Translate":"本地影音 LocalMedia | Google 翻译";
        var parent=Directory.GetParent(AppDomain.CurrentDomain.BaseDirectory.TrimEnd(Path.DirectorySeparatorChar));
        var dir=Path.Combine(parent.FullName,"本机资料","谷歌翻译浏览器");
        Directory.CreateDirectory(dir);
        if ((File.GetAttributes(dir)&FileAttributes.ReparsePoint)!=0) throw new IOException();
        view.CreationProperties=new CoreWebView2CreationProperties {
            UserDataFolder=dir, IsInPrivateModeEnabled=true, Language=English?"en-US":"zh-CN"
        };
        view.Dock=DockStyle.Fill;Controls.Add(view);
        Shown+=async delegate {
            try {await Run();} catch {Console.WriteLine("unavailable");}
            finally { Close(); }
        };
    }
    async Task Run() {
        await view.EnsureCoreWebView2Async(null);
        w=view.CoreWebView2;
        var settings=w.Settings;
        settings.IsPasswordAutosaveEnabled=false;settings.IsGeneralAutofillEnabled=false;
        settings.AreDevToolsEnabled=false;settings.AreHostObjectsAllowed=false;
        settings.IsWebMessageEnabled=false;settings.AreDefaultScriptDialogsEnabled=false;
        w.NewWindowRequested+=(o,e)=>e.Handled=true;
        w.DownloadStarting+=(o,e)=>e.Cancel=true;
        w.PermissionRequested+=(o,e)=>e.State=CoreWebView2PermissionState.Deny;
        w.NavigationStarting+=(o,e)=>{
            if(!Allowed(e.Uri)){e.Cancel=true;failure="redirect";return;}
            nav=e.NavigationId;
        };
        w.NavigationCompleted+=(o,e)=>{
            if(e.NavigationId!=nav) return;
            if(e.HttpStatusCode==429) failure="limited";
            else if(!e.IsSuccess || e.HttpStatusCode>=400) failure="network";
            else loaded=true;
        };
        while(true) {
            string line=await Task.Run(()=>Console.ReadLine());
            if(line==null) break;
            var text=new UTF8Encoding(false,true).GetString(Convert.FromBase64String(line));
            if(text.Length==0 || text.Length>3000) break;
            var result=await Translate(text);
            Console.WriteLine(result);
            if(!result.StartsWith("\""))break;
            await Task.Delay(1300);
        }
    }
    // Recreate the document for each input. Compare the URL and editable source,
    // accept only the target container and wait for two identical final readings.
    async Task<string> Translate(string text) {
        failure=null;loaded=false;nav=0;
        w.Navigate("https://translate.google.com/?sl=ja&tl="+(English?"en":"zh-CN")+"&text="+Uri.EscapeDataString(text)+"&op=translate");
        string prev=null;
        for(int i=0;i<60;i++){
            await Task.Delay(400);
            if(failure!=null)return failure;
            if(!loaded || !Allowed(w.Source))continue;
            var json=await w.ExecuteScriptAsync(@"(()=>{
              const q=new URL(location.href).searchParams;
              const visible=x=>x.getClientRects().length>0;
              if(document.querySelector('iframe[src*=""recaptcha""]') || /unusual traffic|异常流量|请求过于频繁|too many requests/i.test(document.body.innerText)) return 1;
              const box=[...document.querySelectorAll('textarea')].find(x=>visible(x)&&x.value===q.get('text'));
              if(!box||q.get('sl')!=='ja'||q.get('tl')!=='"+(English?"en":"zh-CN")+@"')return null;
              const nodes=[...document.querySelectorAll('span[jsname=""W297wb""],span.ryNqvb')].filter(visible);
              if(!nodes.length)return null;
              return nodes.map(n=>n.innerText.trim()) .join('"+(English?" ":"")+@"').trim()||null;
            })()");
            if(json=="1")return "limited";
            if(json!=null && json.Length<12000 && json.StartsWith("\"") && json==prev &&
               Allowed(w.Source) && System.Web.HttpUtility.ParseQueryString(new Uri(w.Source).Query)["text"]==text) return json;
            prev=json;
        }
        return "timeout";
    }
    [STAThread] static void Main(){
        Console.SetIn(new StreamReader(Console.OpenStandardInput(),new UTF8Encoding(false)));
        Console.SetOut(new StreamWriter(Console.OpenStandardOutput(),new UTF8Encoding(false)){AutoFlush=true});
        Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
        try {Application.Run(new GoogleWindow());} catch {Console.WriteLine("unavailable");}
    }
}
