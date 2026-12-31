using System;
using System.Collections.Concurrent;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

[assembly: AssemblyTitle("本地影音 · LocalMedia")]
[assembly: AssemblyProduct("LocalMedia")]
[assembly: AssemblyVersion("0.1.5.0")]
[assembly: AssemblyFileVersion("0.1.5.0")]
[assembly: AssemblyInformationalVersion("0.1.5")]

namespace LocalMedia {
    static class Program {
        internal const string Title = "本地影音 · LocalMedia 0.1.5";

        [DllImport("user32.dll")] static extern bool SetProcessDpiAwarenessContext(IntPtr context);
        [DllImport("user32.dll")] static extern bool SetProcessDPIAware();

        [STAThread]
        static void Main() {
            try { if (!SetProcessDpiAwarenessContext(new IntPtr(-4))) SetProcessDPIAware(); }
            catch (EntryPointNotFoundException) { SetProcessDPIAware(); }
            Application.EnableVisualStyles();
            Application.SetCompatibleTextRenderingDefault(false);
            try {
                Run();
            } catch (Exception e) {
                MessageBox.Show("启动失败，请完整解压程序并检查 WebView2 运行环境。\n\n" + e.GetBaseException().Message, Title, MessageBoxButtons.OK, MessageBoxIcon.Error);
            }
        }

        static void Run() {
            // The app and the two site helpers must not inherit a shared profile
            // or a runtime/debugging override from the user's environment.
            foreach (string key in Environment.GetEnvironmentVariables().Keys) {
                if (key.StartsWith("WEBVIEW2_",StringComparison.OrdinalIgnoreCase))
                    Environment.SetEnvironmentVariable(key,null);
            }
            string bin = Path.GetFullPath(AppDomain.CurrentDomain.BaseDirectory);
            string drive = Path.GetPathRoot(bin);
            if (drive.StartsWith(@"\\") || new DriveInfo(drive).DriveType != DriveType.Fixed)
                throw new IOException("程序应从本机固定磁盘运行。媒体目录可以单独选择。");
            for (DirectoryInfo d = new DirectoryInfo(bin); d != null; d = d.Parent) {
                string name = d.Name.ToLowerInvariant();
                if ((d.Attributes & FileAttributes.ReparsePoint) != 0 ||
                    name.StartsWith("onedrive") || name.StartsWith("dropbox") ||
                    name == "icloud drive" || name == "iclouddrive" ||
                    name == "google drive" || name == "googledrive")
                    throw new IOException("请选择不含目录链接、未同步的本机程序目录。");
            }
            foreach (string file in new [] {"LocalMedia.Core.exe","Microsoft.Web.WebView2.Core.dll",
                                            "Microsoft.Web.WebView2.WinForms.dll","WebView2Loader.dll"}) {
                string path = Path.Combine(bin,file);
                if (!File.Exists(path) || (File.GetAttributes(path) & FileAttributes.ReparsePoint) != 0)
                    throw new IOException("缺少程序组件或发现链接文件 " + file);
            }
            string local = PrivateDirectory(bin,"本机资料");
            string profile = PrivateDirectory(local,"图形界面");
            // Serialize sessions sharing one local title map, browser profile
            // and task record directory. A crashed process cannot hold this lock.
            using (var mutex = new System.Threading.Mutex(false,@"Local\LocalMedia_Desktop_0_1")) {
                bool acquired;
                try { acquired = mutex.WaitOne(0); }
                catch (System.Threading.AbandonedMutexException) { acquired = true; }
                if (!acquired) {
                    MessageBox.Show("已有一个本地影音窗口正在运行，请先切换到原窗口。",Title);
                    return;
                }
                try { using (var window = new Desktop(bin,profile)) Application.Run(window); }
                finally { mutex.ReleaseMutex(); }
            }
        }

        static string PrivateDirectory(string parent,string name) {
            string path = Path.Combine(parent,name);
            Directory.CreateDirectory(path);
            if ((File.GetAttributes(path) & FileAttributes.ReparsePoint) != 0)
                throw new IOException(name + " 目录被重定向，已停止启动。");
            return path;
        }
    }

    sealed class Desktop : Form {
        const string Stop = "{\"Op\":\"stop\"}";
        const int Limit = 32 * 1024 * 1024 - 32;
        readonly string bin,profile;
        readonly WebView2 view = new WebView2();
        readonly Label notice = new Label();
        readonly JavaScriptSerializer json = new JavaScriptSerializer {MaxJsonLength=Limit,RecursionLimit=32};
        static readonly Encoding Utf8 = new UTF8Encoding(false,true);
        readonly Process worker = new Process();
        readonly BlockingCollection<string> writes = new BlockingCollection<string>();
        readonly Queue<string> pending = new Queue<string>();
        CoreWebView2 core;
        bool started,closing,ended,busy,initialDocument = true;

        public Desktop(string root,string privateProfile) {
            bin=root;
            profile=privateProfile;
            Text=Program.Title;
            Icon=Icon.ExtractAssociatedIcon(Application.ExecutablePath);
            BackColor=Color.FromArgb(247,249,251);
            StartPosition=FormStartPosition.CenterScreen;
            AutoScaleMode=AutoScaleMode.None;
            var screen=Screen.PrimaryScreen.WorkingArea;
            float scale;
            using(var g=Graphics.FromHwnd(IntPtr.Zero)) scale=g.DpiX/96f;
            int width=Math.Max(600,screen.Width-24), height=Math.Max(440,screen.Height-24);
            MinimumSize=new Size(Math.Min(width,(int)(1040*scale)),Math.Min(height,(int)(690*scale)));
            Size=new Size(Math.Min(width,(int)(1390*scale)),Math.Min(height,(int)(880*scale)));
            view.DefaultBackgroundColor=BackColor;
            view.Dock=DockStyle.Fill;
            Controls.Add(view);
            notice.Text="正在启动本地影音…";
            notice.Dock=DockStyle.Fill;
            notice.Font=new Font("Microsoft YaHei UI",11);
            notice.TextAlign=ContentAlignment.MiddleCenter;
            notice.ForeColor=Color.FromArgb(41,77,84);
            notice.BackColor=BackColor;
            Controls.Add(notice);
            notice.BringToFront();
            Shown+=Start;
            FormClosing+=BeforeClose;
            FormClosed+=delegate { if(ended) worker.Dispose(); };
        }

        async void Start(object sender,EventArgs args) {
            try {
                string page;
                using (var stream=Assembly.GetExecutingAssembly().GetManifestResourceStream("LocalMedia.index.html"))
                using (var reader=new StreamReader(stream,Utf8)) page=reader.ReadToEnd();
                var env=await CoreWebView2Environment.CreateAsync(null,profile);
                if(IsDisposed||closing)return;
                if(!String.Equals(Path.GetFullPath(env.UserDataFolder).TrimEnd('\\'),profile.TrimEnd('\\'),StringComparison.OrdinalIgnoreCase))
                    throw new IOException("浏览器配置目录与预期不符，请检查 WebView2 策略。");
                await view.EnsureCoreWebView2Async(env);
                if(IsDisposed||closing)return;
                view.AllowExternalDrop=false;
                core=view.CoreWebView2;
                var s=core.Settings;
                s.AreDevToolsEnabled=false;
                s.IsBuiltInErrorPageEnabled=false;
                s.AreHostObjectsAllowed=false;
                s.AreDefaultContextMenusEnabled=false;
                s.AreBrowserAcceleratorKeysEnabled=false;
                s.IsGeneralAutofillEnabled=false;
                s.IsPasswordAutosaveEnabled=false;
                s.IsStatusBarEnabled=false;
                s.IsWebMessageEnabled=true;
                core.NewWindowRequested+=(o,e)=>{e.Handled=true;};
                core.DownloadStarting+=(o,e)=>{e.Cancel=true;};
                core.LaunchingExternalUriScheme+=(o,e)=>{e.Cancel=true;};
                core.PermissionRequested+=(o,e)=>{e.State=CoreWebView2PermissionState.Deny;};
                core.FrameNavigationStarting+=(o,e)=>{e.Cancel=true;};
                string embedded="data:text/html;charset=utf-8;base64,"+Convert.ToBase64String(Utf8.GetBytes(page));
                core.NavigationStarting+=(o,e)=>{
                    if(!initialDocument || (e.Uri!="about:blank" && e.Uri!=embedded) || e.IsRedirected){e.Cancel=true;return;}
                    initialDocument=false;
                };
                core.NavigationCompleted+=(o,e)=>{
                    if(e.IsSuccess&&!closing)notice.Visible=false;
                    else if(!closing&&notice.Visible)Dispatch(()=>Fail("无法载入内置界面。"));
                };
                core.AddWebResourceRequestedFilter("*",CoreWebView2WebResourceContext.All);
                core.WebResourceRequested+=(o,e)=>{
                    string url=e.Request.Uri;
                    if(url!="about:blank"&&url!=embedded&&!url.StartsWith("data:image/",StringComparison.OrdinalIgnoreCase))
                        e.Response=env.CreateWebResourceResponse(null,403,"Blocked","");
                };
                core.ProcessFailed+=(o,e)=>{
                    if(e.ProcessFailedKind==CoreWebView2ProcessFailedKind.BrowserProcessExited ||
                       e.ProcessFailedKind==CoreWebView2ProcessFailedKind.RenderProcessExited)
                        Dispatch(()=>Fail("界面进程异常退出，将等待当前任务安全结束。"));
                };
                core.WebMessageReceived+=Receive;
                StartWorker();
                core.NavigateToString(page);
            } catch(Exception e) {
                Fail("请检查程序组件、目录写入权限及 Microsoft Edge WebView2 Runtime。\n\n"+e.GetBaseException().Message);
            }
        }

        void StartWorker() {
            worker.StartInfo=new ProcessStartInfo {
                FileName=Path.Combine(bin,"LocalMedia.Core.exe"),
                Arguments="--desktop",WorkingDirectory=bin,
                UseShellExecute=false,CreateNoWindow=true,WindowStyle=ProcessWindowStyle.Hidden,
                RedirectStandardInput=true,RedirectStandardOutput=true,RedirectStandardError=true,
                StandardOutputEncoding=Utf8,StandardErrorEncoding=Encoding.UTF8
            };
            if(!worker.Start())throw new IOException("无法启动本地处理程序。");
            started=true;
            Task.Run(()=> {
                string problem=null;
                try {
                    string line;
                    var output=worker.StandardOutput;
                    while((line=output.ReadLine())!=null) {
                        string copy=line;
                        Dispatch(()=>Reply(copy));
                    }
                    worker.WaitForExit();
                    if(worker.ExitCode!=0)problem="本地处理程序异常退出，请核对任务记录。";
                } catch(Exception e){problem=e.Message;}
                Dispatch(()=>{
                    ended=true;
                    if(!closing||busy||problem!=null)
                        MessageBox.Show(this,problem??"本地处理程序已退出，请先核对执行记录。",Program.Title,MessageBoxButtons.OK,MessageBoxIcon.Warning);
                    Close();
                });
            });
            Task.Run(()=>{
                try {worker.StandardError.BaseStream.CopyTo(Stream.Null);}
                catch(IOException){} catch(InvalidOperationException){}
            });
            Task.Run(()=>{
                try {
                    // Send exact UTF-8 JSON. Framework StandardInput otherwise
                    // inherits the system console codepage on some machines.
                    using(var pipe=worker.StandardInput.BaseStream) {
                        foreach(string item in writes.GetConsumingEnumerable()) {
                            byte[] bytes=Utf8.GetBytes(item+"\n");
                            pipe.Write(bytes,0,bytes.Length);
                            pipe.Flush();
                        }
                    }
                } catch(Exception e){ Dispatch(()=>Fail("无法与本地处理程序通信。\n"+e.Message)); }
            });
        }

        void Dispatch(Action action) {
            try {if(!IsDisposed) BeginInvoke(action);}
            catch(InvalidOperationException){}
        }
        void Fail(string message) {
            if(closing||IsDisposed)return;
            MessageBox.Show(this,message,Program.Title,MessageBoxButtons.OK,MessageBoxIcon.Error);
            Close();
        }
        static bool IsProgress(string line) {
            // Backend only emits a compact four-field object for progress.
            // Do not deserialize large data rows or Base64 thumbnails here.
            return line.IndexOf("\"Kind\":\"progress\"",0,Math.Min(128,line.Length),StringComparison.Ordinal)>=0;
        }
        void Reply(string line) {
            bool progress=IsProgress(line);
            if(!progress)busy=false;
            if(closing)return;
            try{
                core.PostWebMessageAsJson(line);
                if(!progress)Pump();
            }catch(Exception e){Fail("界面通信异常。\n"+e.Message);}
        }
        void Pump() {
            if(busy||closing||pending.Count==0)return;
            busy=true;
            writes.Add(pending.Dequeue());
        }
        void Receive(object sender,CoreWebView2WebMessageReceivedEventArgs e) {
            if(closing||ended||e.Source!="about:blank"||core.Source!="about:blank")return;
            try{
                string raw=e.WebMessageAsJson;
                if(raw.Length>Limit||Utf8.GetByteCount(raw)>Limit||raw.IndexOfAny(new[]{'\r','\n'})>=0)
                    throw new InvalidDataException("请求过大或包含无效换行。");
                var data=json.DeserializeObject(raw) as Dictionary<string,object>;
                object value;
                if(data==null||!data.TryGetValue("Op",out value)||!(value is string))
                    throw new InvalidDataException("无效请求。");
                var op=(string)value;
                if(op=="browse"){
                    // A native modal picker must open after the WebView2
                    // event callback returns, outside its COM message pump.
                    Dispatch(Browse);
                } else if(op=="stop") {
                    if(busy)writes.Add(Stop);
                } else {
                    pending.Enqueue(raw);
                    Pump();
                }
            }catch(Exception error){
                if(!closing)core.PostWebMessageAsJson(json.Serialize(new {Kind="error",Error=error.GetBaseException().Message}));
            }
        }
        void Browse() {
            if(closing||ended)return;
            try{
                string path=FolderPicker.Select(Handle,Path.GetPathRoot(bin));
                if(!closing)core.PostWebMessageAsJson(json.Serialize(new {Kind="browse",Data=path}));
            }catch(Exception error){
                if(!closing)core.PostWebMessageAsJson(json.Serialize(new {Kind="browse",Data="",Error=error.GetBaseException().Message}));
            }
        }
        void BeforeClose(object sender,FormClosingEventArgs e) {
            if(!started||ended){closing=true;return;}
            e.Cancel=true;
            if(closing)return;
            closing=true;
            pending.Clear();
            if(busy){
                notice.Text="正在安全停止…\n\n当前文件核验完成后会自动退出。\n若登录窗口仍在等待，请先关闭登录窗口。";
                notice.Visible=true;
                notice.BringToFront();
                writes.Add(Stop);
            }
            // EOF allows the worker to close its two isolated helpers normally.
            // The output reader waits for its final receipt and process exit.
            writes.CompleteAdding();
        }
    }

    static class FolderPicker {
        [ComImport,Guid("DC1C5A9C-E88A-4DDE-A5A1-60F82A20AEF7")]
        class FileOpenDialog {}
        // IFileDialog, declared through GetResult in its native vtable order.
        [ComImport,Guid("42F85136-DB7E-439C-85F1-E4075D135FC8"),InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
        interface IFileDialog {
            [PreserveSig]int Show(IntPtr owner);
            void SetFileTypes(uint n,IntPtr specs);
            void SetFileTypeIndex(uint n);
            void GetFileTypeIndex(out uint n);
            void Advise(IntPtr events,out uint cookie);
            void Unadvise(uint cookie);
            void SetOptions(uint options);
            void GetOptions(out uint options);
            void SetDefaultFolder(IShellItem item);
            void SetFolder(IShellItem item);
            void GetFolder(out IShellItem item);
            void GetCurrentSelection(out IShellItem item);
            void SetFileName([MarshalAs(UnmanagedType.LPWStr)]string name);
            void GetFileName(out IntPtr name);
            void SetTitle([MarshalAs(UnmanagedType.LPWStr)]string title);
            void SetOkButtonLabel([MarshalAs(UnmanagedType.LPWStr)]string label);
            void SetFileNameLabel([MarshalAs(UnmanagedType.LPWStr)]string label);
            void GetResult(out IShellItem item);
        }
        [ComImport,Guid("43826D1E-E718-42EE-BC55-A1E261C37BFE"),InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
        interface IShellItem {
            void BindToHandler(IntPtr ctx,ref Guid bhid,ref Guid iid,out IntPtr result);
            void GetParent(out IShellItem parent);
            void GetDisplayName(uint kind,out IntPtr name);
        }
        [DllImport("shell32.dll",CharSet=CharSet.Unicode,ExactSpelling=true)]
        static extern int SHCreateItemFromParsingName(string path,IntPtr ctx,ref Guid iid,out IShellItem result);
        public static string Select(IntPtr owner,string start) {
            var dialog=(IFileDialog)new FileOpenDialog();
            IShellItem first=null,chosen=null;
            IntPtr name=IntPtr.Zero;
            try{
                uint flags;
                dialog.GetOptions(out flags);
                const uint PickFolders=0x20,ForceFilesystem=0x40,PathMustExist=0x800,
                           NoChangeDir=8,NoDereferenceLinks=0x100000,DontAddToRecent=0x02000000;
                dialog.SetOptions((flags&~0x1000u)|PickFolders|ForceFilesystem|PathMustExist|NoChangeDir|NoDereferenceLinks|DontAddToRecent);
                dialog.SetTitle("选择文件夹");
                dialog.SetOkButtonLabel("选择此文件夹");
                Guid iid=typeof(IShellItem).GUID;
                Marshal.ThrowExceptionForHR(SHCreateItemFromParsingName(start,IntPtr.Zero,ref iid,out first));
                dialog.SetFolder(first);
                int hr=dialog.Show(owner);
                if(hr==unchecked((int)0x800704C7))return "";
                Marshal.ThrowExceptionForHR(hr);
                dialog.GetResult(out chosen);
                chosen.GetDisplayName(0x80058000,out name); // SIGDN_FILESYSPATH
                var path=Marshal.PtrToStringUni(name);
                if(string.IsNullOrEmpty(path)||!Path.IsPathRooted(path))throw new IOException("请选择本地目录或共享目录。");
                return path;
            }finally{
                if(name!=IntPtr.Zero)Marshal.FreeCoTaskMem(name);
                if(chosen!=null)Marshal.ReleaseComObject(chosen);
                if(first!=null)Marshal.ReleaseComObject(first);
                Marshal.ReleaseComObject(dialog);
            }
        }
    }
}
