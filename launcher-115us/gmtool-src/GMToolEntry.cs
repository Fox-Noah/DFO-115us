using System;
using System.IO;
using System.Linq;
using System.Threading;
using System.Windows.Forms;

namespace Local115US {
 internal static class GMToolEntry {
  [STAThread]
  public static int Main(string[] args) {
   try {
    string clientRoot=Directory.GetParent(Core.Home.TrimEnd(Path.DirectorySeparatorChar)).FullName;
    string packageRoot=Path.Combine(clientRoot,"Server");
    string root=Core.Full(Core.Opt(args,"--root",packageRoot),clientRoot);
    string client=Core.Opt(args,"--client",Core.Client(root));
    if(!System.IO.Path.IsPathRooted(client))client=Core.Full(client,root);
    var package=new PackageContext(root,client,true);
    if(args.Contains("--render-all")){
     Application.EnableVisualStyles();
     Application.SetCompatibleTextRenderingDefault(false);
     string directory=Core.Opt(args,"--render-all",Path.Combine(Core.Home,"gm-preview"));
     var preview=new GMForm(true,package,true);
     preview.Shown+=async(s,e)=>{try{await preview.ExportDesign(directory);}finally{preview.Close();}};
     Application.Run(preview);
     return 0;
    }
    using(var instance=new Mutex(false,"Local\\115US.GM."+package.InstanceKey)) {
     bool owned=false;
     try {
      try { owned=instance.WaitOne(0); } catch(AbandonedMutexException) { owned=true; }
      if(!owned)return 0;
      Application.EnableVisualStyles();
      Application.SetCompatibleTextRenderingDefault(false);
      var form=new GMForm(false,package,true);
      form.Shown+=async(s,e)=>{try{await form.ActivateAsync();}catch(Exception error){MessageBox.Show(form,error.Message,"115US GM 工具",MessageBoxButtons.OK,MessageBoxIcon.Error);}};
      Application.Run(form);
      return 0;
     } finally { if(owned)instance.ReleaseMutex(); }
    }
   } catch(Exception error) {
    MessageBox.Show(error.Message,"115US GM 工具",MessageBoxButtons.OK,MessageBoxIcon.Error);
    return 1;
   }
  }
 }
}
