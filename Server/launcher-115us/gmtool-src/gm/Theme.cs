using System;
using System.Collections.Generic;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Threading;
using System.Threading.Tasks;
using System.Diagnostics;
using System.Windows.Forms;

class WorkspaceHost:Panel {
 public readonly List<Panel> TabPages=new List<Panel>();
 public event EventHandler SelectedIndexChanged;
 public Panel SelectedTab {get{return TabPages.Count==0?null:TabPages[selected];}}
 int selected;
 public void Display(int index){if(index<0||index>=TabPages.Count)return;selected=index;SuspendLayout();foreach(var p in TabPages){if(p.Parent!=this){p.Dock=DockStyle.Fill;Controls.Add(p);}p.Visible=p==SelectedTab;}SelectedTab.BringToFront();ResumeLayout();if(SelectedIndexChanged!=null)SelectedIndexChanged(this,EventArgs.Empty);}
}

class Surface:Panel {
 public Color Stroke=Color.FromArgb(48,55,66);public int Radius=10;
 public Surface(){DoubleBuffered=true;BackColor=Color.FromArgb(23,28,35);Padding=new Padding(18);}
 public static GraphicsPath Shape(Rectangle r,int radius){int d=radius*2;var p=new GraphicsPath();p.AddArc(r.X,r.Y,d,d,180,90);p.AddArc(r.Right-d,r.Y,d,d,270,90);p.AddArc(r.Right-d,r.Bottom-d,d,d,0,90);p.AddArc(r.X,r.Bottom-d,d,d,90,90);p.CloseFigure();return p;}
 protected override void OnPaint(PaintEventArgs e){base.OnPaint(e);e.Graphics.SmoothingMode=SmoothingMode.AntiAlias;using(var p=Shape(new Rectangle(0,0,Width-1,Height-1),Radius))using(var pen=new Pen(Stroke))e.Graphics.DrawPath(pen,p);}
}

class NavButton:Button {
 public bool Active;public int Symbol;bool hover;
 public NavButton(){DoubleBuffered=true;FlatStyle=FlatStyle.Flat;FlatAppearance.BorderSize=0;UseVisualStyleBackColor=false;Size=new Size(190,46);Cursor=Cursors.Hand;Margin=new Padding(0,0,0,4);}
 protected override void OnMouseEnter(EventArgs e){hover=true;Invalidate();base.OnMouseEnter(e);}
 protected override void OnMouseLeave(EventArgs e){hover=false;Invalidate();base.OnMouseLeave(e);}
 protected override void OnGotFocus(EventArgs e){Invalidate();base.OnGotFocus(e);}
 protected override void OnLostFocus(EventArgs e){Invalidate();base.OnLostFocus(e);}
 protected override void OnPaint(PaintEventArgs e){var g=e.Graphics;g.SmoothingMode=SmoothingMode.AntiAlias;var tint=Active?Color.FromArgb(238,197,126):Color.FromArgb(164,177,196);g.Clear(Parent.BackColor);if(Active||hover){using(var path=Surface.Shape(new Rectangle(0,0,Width-1,Height-1),7))using(var fill=new SolidBrush(Active?Color.FromArgb(52,45,34):Color.FromArgb(31,39,51)))g.FillPath(fill,path);}if(Active){using(var pen=new Pen(Color.FromArgb(232,189,105),3))g.DrawLine(pen,1,14,1,Height-14);}Glyphs.Draw(g,new Rectangle(14,13,19,19),Symbol,tint);TextRenderer.DrawText(g,Text,Font,new Rectangle(47,0,Width-56,Height),tint,TextFormatFlags.Left|TextFormatFlags.VerticalCenter|TextFormatFlags.SingleLine|TextFormatFlags.EndEllipsis);if(Focused&&ShowFocusCues)ControlPaint.DrawFocusRectangle(g,new Rectangle(5,5,Width-10,Height-10),tint,BackColor);}
}

static class Glyphs {
 public static void Draw(Graphics g,Rectangle r,int type,Color color){g.SmoothingMode=SmoothingMode.AntiAlias;using(var p=new Pen(color,1.65f)){float x=r.X,y=r.Y,w=r.Width,h=r.Height;switch(type%10){
 case 0:g.DrawEllipse(p,x+w*.32f,y,w*.36f,h*.36f);g.DrawArc(p,x+w*.08f,y+h*.43f,w*.84f,h*.65f,180,180);break;
 case 1:g.DrawRectangle(p,x+w*.12f,y+h*.24f,w*.76f,h*.67f);g.DrawArc(p,x+w*.3f,y,w*.4f,h*.5f,180,180);g.DrawLine(p,x+w*.12f,y+h*.48f,x+w*.88f,y+h*.48f);break;
 case 2:g.DrawLine(p,x,y+h,x+w,y);g.DrawLine(p,x+w*.2f,y+h*.55f,x+w*.5f,y+h*.85f);g.DrawLine(p,x+w*.65f,y,x+w,y+h*.35f);break;
 case 3:g.DrawPolygon(p,new[]{new PointF(x+w*.5f,y),new PointF(x+w,y+h*.25f),new PointF(x+w,y+h*.75f),new PointF(x+w*.5f,y+h),new PointF(x,y+h*.75f),new PointF(x,y+h*.25f)});g.DrawLine(p,x,y+h*.25f,x+w*.5f,y+h*.5f);g.DrawLine(p,x+w,y+h*.25f,x+w*.5f,y+h*.5f);g.DrawLine(p,x+w*.5f,y+h*.5f,x+w*.5f,y+h);break;
 case 4:g.DrawPolygon(p,new[]{new PointF(x,y+h*.2f),new PointF(x+w*.3f,y),new PointF(x+w*.5f,y+h*.2f),new PointF(x+w*.7f,y),new PointF(x+w,y+h*.2f),new PointF(x+w*.8f,y+h*.5f),new PointF(x+w*.75f,y+h),new PointF(x+w*.25f,y+h),new PointF(x+w*.2f,y+h*.5f)});break;
 case 5:g.DrawPolygon(p,new[]{new PointF(x+w*.5f,y),new PointF(x+w*.15f,y+h*.55f),new PointF(x+w*.48f,y+h*.55f),new PointF(x+w*.3f,y+h),new PointF(x+w*.9f,y+h*.36f),new PointF(x+w*.55f,y+h*.36f)});break;
 case 6:g.DrawPolygon(p,new[]{new PointF(x+w*.5f,y),new PointF(x+w,y+h*.4f),new PointF(x+w*.5f,y+h),new PointF(x,y+h*.4f)});g.DrawLine(p,x+w*.5f,y,x+w*.5f,y+h);break;
 case 7:g.DrawRectangle(p,x+w*.15f,y,w*.7f,h);g.DrawLine(p,x+w*.3f,y+h*.3f,x+w*.7f,y+h*.3f);g.DrawLine(p,x+w*.3f,y+h*.55f,x+w*.7f,y+h*.55f);break;
 case 8:g.DrawRectangle(p,x,y+h*.15f,w,h*.7f);g.DrawLine(p,x,y+h*.15f,x+w*.5f,y+h*.55f);g.DrawLine(p,x+w,y+h*.15f,x+w*.5f,y+h*.55f);break;
 default:g.DrawEllipse(p,x,y,w,h);g.DrawLine(p,x+w*.5f,y+h*.2f,x+w*.5f,y+h*.55f);g.DrawLine(p,x+w*.5f,y+h*.55f,x+w*.75f,y+h*.7f);break;
 }}}
 public static Image Bitmap(int type,Color color){var b=new Bitmap(32,32);using(var g=Graphics.FromImage(b))Draw(g,new Rectangle(6,6,20,20),type,color);return b;}
}

class ArtResult {public Image Image;public int Rarity=-1;}
class ClientArt:IDisposable {
 readonly Dictionary<uint,ArtResult> cache=new Dictionary<uint,ArtResult>();
 readonly SemaphoreSlim gate=new SemaphoreSlim(1,1);Process worker;Local115US.OwnedProcess workerOwner;bool unavailable,disposed;Local115US.PackageContext context;
 public ClientArt(Local115US.PackageContext context){this.context=context;}
 public static Color Rarity(int value){Color[] colors={Color.FromArgb(229,237,245),Color.FromArgb(104,213,237),Color.FromArgb(185,130,255),Color.FromArgb(248,115,237),Color.FromArgb(255,194,71),Color.FromArgb(255,115,115),Color.FromArgb(255,131,56),Color.FromArgb(244,190,104),Color.FromArgb(104,220,197)};return value>=0&&value<colors.Length?colors[value]:Color.FromArgb(171,179,188);}
 public async Task<ArtResult> Get(uint id){await gate.WaitAsync();try{ArtResult found;if(cache.TryGetValue(id,out found))return found;if(disposed||unavailable)return new ArtResult();var result=await Task.Run(()=>Read(id));cache[id]=result;return result;}finally{gate.Release();}}
 ArtResult Read(uint id){try{if(worker==null){string module=context.Module;string pvf=Path.GetFullPath(Path.Combine(module,"..","client-build","Script.inner.pvf"));string packs=Path.Combine(context.Client,"ImagePacks2");if(!File.Exists(pvf)||!Directory.Exists(packs)){unavailable=true;return new ArtResult();}string exe=Program.ExtractBackend(context.Root);worker=new Process{StartInfo=new ProcessStartInfo(exe,Local115US.Core.Args("-desktop-icons",packs,"-pvf-archive",pvf)){UseShellExecute=false,CreateNoWindow=true,RedirectStandardInput=true,RedirectStandardOutput=true,RedirectStandardError=true,StandardOutputEncoding=new System.Text.UTF8Encoding(false),StandardErrorEncoding=new System.Text.UTF8Encoding(false)}};worker.StartInfo.WorkingDirectory=context.Root;Local115US.RobotLaunch.ClearInherited(worker.StartInfo);workerOwner=Local115US.OwnedProcess.Start(worker);worker.BeginErrorReadLine();var ready=Program.Parse(Line(worker));if(!Program.Bool(ready,"ready"))throw new Exception("Asset reader not ready");}worker.StandardInput.WriteLine(Program.Json.Serialize(new{id}));worker.StandardInput.Flush();var row=Program.Parse(Line(worker));var result=new ArtResult();if(row.ContainsKey("rarity"))result.Rarity=Convert.ToInt32(row["rarity"]);string png=Program.Str(row,"png");if(png!=""){using(var stream=new MemoryStream(Convert.FromBase64String(png)))using(var image=Image.FromStream(stream))result.Image=new Bitmap(image);}return result;}catch{unavailable=true;if(workerOwner!=null){workerOwner.Dispose();workerOwner=null;}return new ArtResult();}}
 static string Line(Process p){var line=p.StandardOutput.ReadLineAsync();if(!line.Wait(30000))throw new TimeoutException("Icon reader timeout");return line.Result;}
 public void Dispose(){disposed=true;if(workerOwner!=null){workerOwner.Dispose();workerOwner=null;}if(worker!=null){try{if(!worker.HasExited)worker.Kill();}catch{}worker.Dispose();}/* Controls can still paint cached images while their parent is closing. */}
}

class ItemTile:Button {
 public string ItemName,Caption,Quantity;public uint ID;public ArtResult Art=new ArtResult();public bool Selected;bool hover;
 public ItemTile(){DoubleBuffered=true;Size=new Size(160,158);Margin=new Padding(0,0,12,12);Cursor=Cursors.Hand;FlatStyle=FlatStyle.Flat;AccessibleRole=AccessibleRole.PushButton;}
 protected override void OnMouseEnter(EventArgs e){hover=true;Invalidate();base.OnMouseEnter(e);}
 protected override void OnMouseLeave(EventArgs e){hover=false;Invalidate();base.OnMouseLeave(e);}
 protected override void OnGotFocus(EventArgs e){Invalidate();base.OnGotFocus(e);}
 protected override void OnLostFocus(EventArgs e){Invalidate();base.OnLostFocus(e);}
 protected override void OnPaint(PaintEventArgs e){var g=e.Graphics;g.SmoothingMode=SmoothingMode.AntiAlias;g.Clear(Parent.BackColor);var r=new Rectangle(0,0,Width-1,Height-1);using(var p=Surface.Shape(r,8)){using(var b=new SolidBrush(Selected?Color.FromArgb(48,43,33):hover?Color.FromArgb(32,40,52):Color.FromArgb(19,25,34)))g.FillPath(b,p);using(var pen=new Pen(Selected||Focused?Color.FromArgb(232,189,105):hover?Color.FromArgb(85,97,117):Color.FromArgb(48,55,66)))g.DrawPath(pen,p);}var muted=Color.FromArgb(145,156,170);TextRenderer.DrawText(g,Caption,Font,new Rectangle(12,9,Width-24,18),muted,TextFormatFlags.EndEllipsis);var icon=new Rectangle(13,34,44,44);using(var b=new SolidBrush(Color.FromArgb(28,35,45)))g.FillRectangle(b,icon);using(var p=new Pen(Color.FromArgb(67,73,86)))g.DrawRectangle(p,icon);if(Art.Image!=null){g.InterpolationMode=InterpolationMode.NearestNeighbor;int w=Math.Min(40,Art.Image.Width),h=Math.Min(40,Art.Image.Height);g.DrawImage(Art.Image,new Rectangle(icon.X+(44-w)/2,icon.Y+(44-h)/2,w,h));}else Glyphs.Draw(g,new Rectangle(24,45,23,23),3,muted);if(Quantity!="")TextRenderer.DrawText(g,Quantity,Font,new Rectangle(66,54,Width-78,22),Color.FromArgb(232,189,105),TextFormatFlags.Right);TextRenderer.DrawText(g,ItemName,Font,new Rectangle(12,85,Width-24,39),ClientArt.Rarity(Art.Rarity),TextFormatFlags.WordBreak|TextFormatFlags.EndEllipsis);using(var small=new Font("Segoe UI",8))TextRenderer.DrawText(g,"#"+ID,small,new Rectangle(12,Height-20,Width-24,18),muted,TextFormatFlags.Left);}
}

class ItemBoard:FlowLayoutPanel {
 public Action<Dictionary<string,object>> Pick;public Func<uint,Task<ArtResult>> GetArt;
 readonly List<ItemTile> tiles=new List<ItemTile>();int generation;
 public ItemBoard(){NativeTheme.Dark(this);Dock=DockStyle.Fill;AutoScroll=true;BackColor=Color.FromArgb(23,28,35);DoubleBuffered=true;Padding=new Padding(0,4,0,0);}
 protected override void OnSizeChanged(EventArgs e){base.OnSizeChanged(e);foreach(Control child in Controls)if(child is EmptyItems)child.Size=new Size(Math.Max(100,ClientSize.Width-8),Math.Max(30,ClientSize.Height-12));}
 public void Mark(Dictionary<string,object> row){foreach(var tile in tiles){tile.Selected=Object.ReferenceEquals(tile.Tag,row);tile.Invalidate();}}
 public void SetRows(IEnumerable<Dictionary<string,object>> rows,string idKey,string captionKey,string quantityKey){generation++;int current=generation;SuspendLayout();foreach(var old in tiles)old.Dispose();tiles.Clear();Controls.Clear();foreach(var row in rows){var tile=new ItemTile{ID=Convert.ToUInt32(row[idKey]),ItemName=Program.Str(row,"name"),Caption=captionKey=="container"?GMForm.ContainerText(Program.Str(row,captionKey))+" · "+Program.Str(row,"slot"):Program.Str(row,captionKey),Quantity=quantityKey==""?"":"×"+Program.Str(row,quantityKey),Tag=row};tile.AccessibleName=tile.ItemName+" #"+tile.ID;tile.Click+=(s,e)=>{foreach(var t in tiles){t.Selected=t==tile;t.Invalidate();}if(Pick!=null)Pick(row);};tiles.Add(tile);Controls.Add(tile);LoadArt(tile,current);}AutoScroll=tiles.Count>0;if(tiles.Count==0)Controls.Add(new EmptyItems{Size=new Size(Math.Max(100,ClientSize.Width-8),Math.Max(30,ClientSize.Height-12)),Margin=new Padding(0),Font=Font});ResumeLayout();}
 async void LoadArt(ItemTile tile,int current){if(GetArt==null)return;var result=await GetArt(tile.ID);if(IsDisposed||current!=generation||tile.IsDisposed)return;tile.Art=result;tile.Invalidate();}
}

partial class GMForm {
 readonly Dictionary<uint,ArtResult> gridArt=new Dictionary<uint,ArtResult>();readonly HashSet<uint> pendingArt=new HashSet<uint>();
 readonly FlowLayoutPanel navigation=new FlowLayoutPanel();readonly List<NavButton> navButtons=new List<NavButton>();readonly ItemBoard inventoryBoard=new ItemBoard();ClientArt clientArt;Panel inventoryView;
 Task<ArtResult> Art(uint id){if(preview)return Task.FromResult(new ArtResult());if(clientArt==null)clientArt=new ClientArt(package);return clientArt.Get(id);}
 public static string ContainerText(string value){return ContainerLabel(value);}
 void GridIcons(DataGridView grid,string idKey,int nameColumn){grid.CellPainting+=(s,e)=>{if(e.RowIndex<0||e.ColumnIndex!=nameColumn||grid.Rows[e.RowIndex].Tag==null)return;var data=(Dictionary<string,object>)grid.Rows[e.RowIndex].Tag;uint id=Convert.ToUInt32(data[idKey]);ArtResult asset;if(!gridArt.TryGetValue(id,out asset)){LoadGridArt(grid,id);asset=new ArtResult();}e.PaintBackground(e.ClipBounds,true);if(asset.Image!=null){e.Graphics.InterpolationMode=InterpolationMode.NearestNeighbor;e.Graphics.DrawImage(asset.Image,new Rectangle(e.CellBounds.X+7,e.CellBounds.Y+5,32,32));}else Glyphs.Draw(e.Graphics,new Rectangle(e.CellBounds.X+11,e.CellBounds.Y+10,22,22),3,Color.FromArgb(145,156,170));TextRenderer.DrawText(e.Graphics,Convert.ToString(e.Value),grid.Font,new Rectangle(e.CellBounds.X+46,e.CellBounds.Y,e.CellBounds.Width-51,e.CellBounds.Height),ClientArt.Rarity(asset.Rarity),TextFormatFlags.VerticalCenter|TextFormatFlags.EndEllipsis);e.Handled=true;};}
 async void LoadGridArt(DataGridView grid,uint id){if(!pendingArt.Add(id))return;var asset=await Art(id);if(IsDisposed)return;gridArt[id]=asset;pendingArt.Remove(id);if(!grid.IsDisposed)grid.Invalidate();}
 void Build(bool standalone){
  var root=new TableLayoutPanel{Dock=DockStyle.Fill,ColumnCount=1,RowCount=4,Padding=new Padding(0),Margin=new Padding(0)};
  root.RowStyles.Add(new RowStyle(SizeType.Absolute,54));
  root.RowStyles.Add(new RowStyle(SizeType.Absolute,108));
  root.RowStyles.Add(new RowStyle(SizeType.Percent,100));
  root.RowStyles.Add(new RowStyle(SizeType.Absolute,52));
  Controls.Add(root);
  root.Controls.Add(WindowChrome(),0,0);

  var context=new Surface{Dock=DockStyle.Fill,Margin=new Padding(18,6,18,8),Padding=new Padding(14,8,14,8),Radius=10};
  root.Controls.Add(context,0,1);
  var contextLayout=new TableLayoutPanel{Dock=DockStyle.Fill,ColumnCount=2,RowCount=1,Margin=new Padding(0)};
  contextLayout.ColumnStyles.Add(new ColumnStyle(SizeType.Percent,100));
  contextLayout.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute,300));
  contextLayout.RowStyles.Add(new RowStyle(SizeType.Percent,100));
  context.Controls.Add(contextLayout);

  StyleInput(accounts);StyleInput(characters);StyleInput(operationReason);
  accounts.DropDownStyle=characters.DropDownStyle=ComboBoxStyle.DropDownList;
  operationReason.Text="GM调整";
  var targetFields=new FlowLayoutPanel{Dock=DockStyle.Fill,WrapContents=false,FlowDirection=FlowDirection.LeftToRight,Padding=new Padding(0),Margin=new Padding(0)};
  targetFields.Controls.Add(TargetField("管理账号",accounts,170));
  targetFields.Controls.Add(TargetField("当前角色",characters,180));
  targetFields.Controls.Add(TargetField("操作原因",operationReason,150));
  var overview=new FlowLayoutPanel{FlowDirection=FlowDirection.TopDown,WrapContents=false,AutoSize=true,Width=150,Margin=new Padding(8,6,0,0),Padding=new Padding(0)};
  target.AutoSize=true;target.MaximumSize=new Size(148,0);target.Font=new Font(Font.FontFamily,10F,FontStyle.Bold);target.ForeColor=gold;target.Text="请选择角色";target.Margin=new Padding(0,0,0,2);overview.Controls.Add(target);
  balances.AutoSize=true;balances.ForeColor=Muted;balances.MaximumSize=new Size(148,0);balances.Margin=new Padding(0);overview.Controls.Add(balances);
  targetFields.Controls.Add(overview);
  contextLayout.Controls.Add(targetFields,0,0);
  var contextActions=new FlowLayoutPanel{Dock=DockStyle.Right,AutoSize=false,Width=282,WrapContents=false,FlowDirection=FlowDirection.LeftToRight,Padding=new Padding(0),Margin=new Padding(0)};
  var connectButton=Button("连接 / 刷新",Connect);connectButton.AutoSize=false;connectButton.Width=140;connectButton.Font=new Font(Font.FontFamily,8.5F);contextActions.Controls.Add(connectButton);
  if(Program.Cloud){var maintenanceButton=Button("进入维护",Maintenance,true);maintenanceButton.AutoSize=false;maintenanceButton.Width=140;maintenanceButton.Font=new Font(Font.FontFamily,8.5F);contextActions.Controls.Add(maintenanceButton);var resumeButton=Button("恢复开服",Resume);resumeButton.AutoSize=false;resumeButton.Width=140;resumeButton.Font=new Font(Font.FontFamily,8.5F);contextActions.Controls.Add(resumeButton);}
  else{var stopButton=Button("停止服务端",StopLocalServer);stopButton.AutoSize=false;stopButton.Width=140;stopButton.Font=new Font(Font.FontFamily,8.5F);contextActions.Controls.Add(stopButton);}
  contextLayout.Controls.Add(contextActions,1,0);
  accounts.SelectedIndexChanged+=async(s,e)=>{if(!loading){ClearTarget();await Run(LoadCharacters);}};
  characters.SelectedIndexChanged+=async(s,e)=>{if(!loading){ClearTarget();await Run(LoadCharacter);}};

  var center=new TableLayoutPanel{Dock=DockStyle.Fill,ColumnCount=2,RowCount=1,Padding=new Padding(18,0,18,0),Margin=new Padding(0)};
  center.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute,232));
  center.ColumnStyles.Add(new ColumnStyle(SizeType.Percent,100));
  root.Controls.Add(center,0,2);

  var rail=new Surface{Dock=DockStyle.Fill,MinimumSize=new Size(210,0),Padding=new Padding(12,16,12,12),Margin=new Padding(0,0,18,0)};
  center.Controls.Add(rail,0,0);
  var railLayout=new TableLayoutPanel{Dock=DockStyle.Fill,ColumnCount=1,RowCount=3,Margin=new Padding(0)};
  railLayout.RowStyles.Add(new RowStyle(SizeType.Absolute,34));
  railLayout.RowStyles.Add(new RowStyle(SizeType.Percent,100));
  railLayout.RowStyles.Add(new RowStyle(SizeType.Absolute,116));
  rail.Controls.Add(railLayout);
  var menuCaption=Label("工作空间");menuCaption.ForeColor=Muted;menuCaption.Font=new Font(Font.FontFamily,10F,FontStyle.Bold);menuCaption.Margin=new Padding(10,0,0,0);railLayout.Controls.Add(menuCaption,0,0);
  navigation.Dock=DockStyle.Fill;navigation.BackColor=panel;navigation.WrapContents=false;navigation.FlowDirection=FlowDirection.TopDown;navigation.AutoScroll=true;NativeTheme.Dark(navigation);navigation.Margin=new Padding(0);railLayout.Controls.Add(navigation,0,1);
  var sideNote=new FlowLayoutPanel{Dock=DockStyle.Fill,FlowDirection=FlowDirection.TopDown,WrapContents=false};
  var security=Label("●  修改前自动备份");security.ForeColor=Color.FromArgb(104,220,197);sideNote.Controls.Add(security);
  var trace=Label("操作留痕 · 重试防重复");trace.ForeColor=Muted;sideNote.Controls.Add(trace);
  location.AutoSize=true;location.MaximumSize=new Size(188,42);location.Margin=new Padding(0,6,0,0);location.ForeColor=Muted;location.Font=new Font(Font.FontFamily,8F);sideNote.Controls.Add(location);
  railLayout.Controls.Add(sideNote,0,2);

  var main=new TableLayoutPanel{Dock=DockStyle.Fill,ColumnCount=1,RowCount=2,Padding=new Padding(0),Margin=new Padding(0)};
  main.RowStyles.Add(new RowStyle(SizeType.Absolute,66));
  main.RowStyles.Add(new RowStyle(SizeType.Percent,100));
  center.Controls.Add(main,1,0);
  var heading=new Surface{Dock=DockStyle.Top,Height=56,Padding=new Padding(16,6,16,6),Margin=new Padding(0,0,0,10),Radius=10};
  pageHeading.AutoSize=false;pageHeading.Bounds=new Rectangle(16,8,700,24);pageHeading.Font=new Font(Font.FontFamily,12F,FontStyle.Bold);pageHeading.ForeColor=text;pageHeading.TextAlign=ContentAlignment.MiddleLeft;heading.Controls.Add(pageHeading);
  pageDescription.AutoSize=false;pageDescription.Bounds=new Rectangle(16,34,700,16);pageDescription.Font=new Font(Font.FontFamily,8.5F);pageDescription.ForeColor=Muted;pageDescription.TextAlign=ContentAlignment.MiddleLeft;heading.Controls.Add(pageDescription);
  main.Controls.Add(heading,0,0);
  workspace.Dock=DockStyle.Fill;workspace.BackColor=bg;workspace.Margin=new Padding(0);main.Controls.Add(workspace,0,1);

  BuildProperties();BuildInventory();BuildCatalog("发放装备","equipment");BuildCatalog("发放物品","stackable");BuildCatalog("时装管理","avatar");BuildVP();BuildMaterials();BuildQuests();BuildMail();BuildAudit();if(Program.Cloud)BuildPlayers();
  for(int i=0;i<workspace.TabPages.Count;i++){int index=i;var button=new NavButton{Text=workspace.TabPages[i].Text,Symbol=i==10?0:i,Font=new Font(Font.FontFamily,10F)};button.Click+=(s,e)=>SelectPage(index);navigation.Controls.Add(button);navButtons.Add(button);}
  Action fitNavigation=()=>{int width=Math.Max(174,rail.ClientSize.Width-rail.Padding.Horizontal);foreach(var nav in navButtons){nav.Width=width;nav.Height=46;}center.ColumnStyles[0].Width=width+rail.Padding.Horizontal+rail.Margin.Horizontal+8;};
  foreach(var nav in navButtons)nav.FontChanged+=(s,e)=>fitNavigation();navigation.FontChanged+=(s,e)=>fitNavigation();navigation.SizeChanged+=(s,e)=>fitNavigation();fitNavigation();
  if(Program.Cloud)navigation.Controls.SetChildIndex(navButtons[10],0);
  workspace.SelectedIndexChanged+=async(s,e)=>{if(!loaded||role==0||busy)return;var name=workspace.SelectedTab.Text;if(name=="任务管理")await Run(LoadQuests);if(name=="邮件管理")await Run(LoadMail);if(name=="晶体仓库")await Run(LoadMaterials);if(name=="VP技能")await Run(LoadVP);};
  SelectPage(0);Grid(bag,"位置","物品编号","物品名字","数量");

  var statusBar=new TableLayoutPanel{Dock=DockStyle.Fill,ColumnCount=2,Padding=new Padding(18,6,18,8),Margin=new Padding(0)};
  statusBar.ColumnStyles.Add(new ColumnStyle(SizeType.Percent,100));
  statusBar.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute,150));
  state.Dock=DockStyle.Fill;state.AutoEllipsis=true;state.ForeColor=Color.FromArgb(104,220,197);state.Text="准备连接";state.TextAlign=ContentAlignment.MiddleLeft;statusBar.Controls.Add(state,0,0);
  var logButton=new ActionButton{Text="查看操作结果",Dock=DockStyle.Fill,Font=new Font(Font.FontFamily,9.5F),Height=36,MinimumSize=new Size(132,36),Margin=new Padding(0)};logButton.Click+=(s,e)=>ShowOperationResult();statusBar.Controls.Add(logButton,1,0);
  root.Controls.Add(statusBar,0,3);
  output.Text="115US GM · 选择账号和角色开始管理";
 }

 void ShowOperationResult(){using(var dialog=new Form{Text="115US · 操作结果",Size=new Size(850,520),StartPosition=FormStartPosition.CenterParent,BackColor=bg,ForeColor=text,Font=Font,MinimizeBox=false,MaximizeBox=false}){var result=new TextBox{Multiline=true,ReadOnly=true,Dock=DockStyle.Fill,ScrollBars=ScrollBars.Both,WordWrap=false,BackColor=bg,ForeColor=text,BorderStyle=BorderStyle.None,Text=output.Text,Font=new Font("Consolas",10F)};dialog.Padding=new Padding(22);dialog.Controls.Add(result);dialog.ShowDialog(this);}}
 void SelectPage(int i){workspace.Display(i);UpdatePageHeading(i);for(int j=0;j<navButtons.Count;j++){navButtons[j].Active=i==j;navButtons[j].Invalidate();}}
 Surface Card(string title,string hint,params Control[] controls){
  var card=new Surface{Width=330,MinimumSize=new Size(300,180),AutoSize=true,AutoSizeMode=AutoSizeMode.GrowAndShrink,Margin=new Padding(0,0,18,18),Padding=new Padding(18)};
  var stack=new TableLayoutPanel{Dock=DockStyle.Fill,ColumnCount=1,AutoSize=true,AutoSizeMode=AutoSizeMode.GrowAndShrink,Margin=new Padding(0),Padding=new Padding(0)};
  stack.ColumnStyles.Add(new ColumnStyle(SizeType.Percent,100));
  card.Controls.Add(stack);
  var heading=Label(title,13);heading.Font=new Font(Font.FontFamily,13F,FontStyle.Bold);heading.Margin=new Padding(0,0,0,6);
  var note=Label(hint);note.ForeColor=Muted;note.Margin=new Padding(0,0,0,12);
  int row=0;
  foreach(var c in new Control[]{heading,note}.Concat(controls)){stack.RowStyles.Add(new RowStyle(SizeType.AutoSize));c.Dock=DockStyle.Fill;stack.Controls.Add(c,0,row++);}
  return card;
 }

 void BuildProperties(){var page=Page("角色属性");workspace.TabPages.Add(page);var p=new FlowLayoutPanel{Dock=DockStyle.Fill,AutoScroll=true,WrapContents=true,Margin=new Padding(0)};NativeTheme.Dark(p);page.Controls.Add(p);Number(goldSet,0,UInt32.MaxValue,0);Number(ceraSet,0,UInt32.MaxValue,0);Number(coinSet,0,UInt32.MaxValue,0);Number(level,2,255,115);foreach(var n in new[]{goldSet,ceraSet,coinSet,level})n.Width=235;
  p.Controls.Add(Card("角色等级","同步累计经验，保留转职与觉醒。",Field("目标等级",level),Button("保存等级",async()=>{levelReason.Text=Reason(operationReason);await SetLevel();},true)));
  p.Controls.Add(Card("角色金币","设置当前角色的金币余额。",Field("金币余额",goldSet),Button("保存金币",()=>Command("gold_set",new{value=goldSet.Value},"金币设为 "+goldSet.Value),true)));
  p.Controls.Add(Card("账号点券","同一账号下的角色共享。",Field("点券余额",ceraSet),Button("保存点券",()=>Command("cera_set",new{value=ceraSet.Value},"账号点券设为 "+ceraSet.Value),true)));
  p.Controls.Add(Card("复活币","调整当前角色的复活币数量。",Field("持有数量",coinSet),Button("保存复活币",()=>Command("coin_set",new{value=coinSet.Value},"复活币设为 "+coinSet.Value),true)));
  foreach(var n in new[]{spSet,spAlt}){Number(n,0,65535,0);n.Width=100;}var points=Flow();points.Controls.Add(Field("普通 SP",spSet));points.Controls.Add(Field("双天赋 SP",spAlt));p.Controls.Add(Card("技能点 SP","两套天赋分别保存。",points,Button("保存 SP",()=>Command("sp_set",new{value=spSet.Value,secondary=spAlt.Value},"设置两个天赋页的SP"),true)));
  var badge=Label("05 进化槽     /     03 强化槽",11);badge.ForeColor=gold;badge.Margin=new Padding(0,21,0,18);p.Controls.Add(Card("技能进化 VP","115 版本的技能进化与强化配置。",badge,Button("打开 VP 配置",()=>{SelectPage(5);return Task.FromResult(0);},true)));ArrangeCards(p);
 }
 void BuildInventory(){
  NativeTheme.Cue(bagQuery,"搜索名称或物品编号");
  var page=Page("背包与装备");workspace.TabPages.Add(page);
  var layout=new TableLayoutPanel{Dock=DockStyle.Fill,RowCount=3,Margin=new Padding(0)};
  layout.RowStyles.Add(new RowStyle(SizeType.Absolute,92));
  layout.RowStyles.Add(new RowStyle(SizeType.Percent,100));
  layout.RowStyles.Add(new RowStyle(SizeType.Absolute,250));
  page.Controls.Add(layout);

  var top=new Surface{Dock=DockStyle.Fill,Padding=new Padding(14,10,14,8),Margin=new Padding(0,0,0,12)};
  var tools=new FlowLayoutPanel{Dock=DockStyle.Fill,WrapContents=true,FlowDirection=FlowDirection.LeftToRight,Padding=new Padding(0),Margin=new Padding(0)};
  StyleInput(bagQuery);bagQuery.Width=260;
  StyleInput(bagFilter);bagFilter.Width=160;bagFilter.DropDownStyle=ComboBoxStyle.DropDownList;
  bagFilter.Items.AddRange(new object[]{"全部容器","普通背包","穿戴装备","时装栏","宠物栏"});bagFilter.SelectedIndex=0;
  tools.Controls.Add(bagQuery);tools.Controls.Add(bagFilter);
  var refreshButton=Button("刷新物品",Snapshot);refreshButton.AutoSize=false;refreshButton.Width=120;refreshButton.Font=new Font(Font.FontFamily,8.5F);tools.Controls.Add(refreshButton);
  var viewButton=Button("网格 / 列表",()=>{inventoryGrid.Visible=!inventoryGrid.Visible;inventoryBoard.Visible=!inventoryGrid.Visible;if(inventoryGrid.Visible)inventoryGrid.BringToFront();else inventoryBoard.BringToFront();return Task.FromResult(0);});viewButton.AutoSize=false;viewButton.Width=120;viewButton.Font=new Font(Font.FontFamily,8.5F);tools.Controls.Add(viewButton);
  top.Controls.Add(tools);layout.Controls.Add(top,0,0);
  bagQuery.TextChanged+=(s,e)=>RenderInventory();bagFilter.SelectedIndexChanged+=(s,e)=>RenderInventory();

  inventoryView=new Surface{Dock=DockStyle.Fill,Padding=new Padding(12),Margin=new Padding(0,0,0,12)};
  Grid(inventoryGrid,"容器","槽位","编号","名字","数量","强化/增幅","锻造");GridIcons(inventoryGrid,"template",3);
  inventoryGrid.Columns[3].FillWeight=230;inventoryGrid.Visible=false;inventoryGrid.SelectionChanged+=(s,e)=>SelectInventory();
  inventoryView.Controls.Add(inventoryGrid);
  inventoryBoard.GetArt=Art;inventoryBoard.Pick=row=>SelectTagged(inventoryGrid,row);inventoryView.Controls.Add(inventoryBoard);
  layout.Controls.Add(inventoryView,0,1);

  Number(editCount,1,UInt32.MaxValue,1);Number(editUpgrade,0,31,0);Number(editAmplify,0,4,0);Number(editAmpValue,0,255,0);Number(editForge,0,8,0);
  foreach(var n in new[]{editCount,editUpgrade,editAmplify,editAmpValue,editForge})n.Width=90;
  var editor=new Surface{Dock=DockStyle.Fill,Padding=new Padding(0),Margin=new Padding(0)};
  var editorGrid=new TableLayoutPanel{Dock=DockStyle.Fill,ColumnCount=1,RowCount=2,Padding=new Padding(16,10,16,12),Margin=new Padding(0)};
  editorGrid.RowStyles.Add(new RowStyle(SizeType.Absolute,88));
  editorGrid.RowStyles.Add(new RowStyle(SizeType.Percent,100));
  var bottom=new FlowLayoutPanel{Dock=DockStyle.Fill,FlowDirection=FlowDirection.TopDown,WrapContents=true,AutoScroll=true,Padding=new Padding(0,8,0,0),Margin=new Padding(0)};
  var fields=Flow();fields.WrapContents=true;
  foreach(var c in new[]{Field("数量",editCount),Field("强化 / 增幅",editUpgrade),Field("红字类型",editAmplify),Field("红字数值",editAmpValue),Field("武器锻造",editForge)})fields.Controls.Add(c);
  bottom.Controls.Add(fields);
  var buttons=Flow();buttons.Controls.Add(Button("保存选中物品",EditSelected,true));buttons.Controls.Add(Button("删除选中物品",DeleteSelected));
  bottom.Controls.Add(buttons);
  var noteRow=Flow();var note=Label("红字：1 体力 / 2 精神 / 3 力量 / 4 智力");note.ForeColor=Muted;note.Margin=new Padding(8,6,0,0);noteRow.Controls.Add(note);bottom.Controls.Add(noteRow);
  selectedItem.Dock=DockStyle.Fill;selectedItem.Height=88;
  editorGrid.Controls.Add(selectedItem,0,0);editorGrid.Controls.Add(bottom,0,1);
  editor.Controls.Add(editorGrid);layout.Controls.Add(editor,0,2);
 }


 static void SelectTagged(DataGridView grid,Dictionary<string,object> item){foreach(DataGridViewRow row in grid.Rows)if(Object.ReferenceEquals(row.Tag,item)){grid.ClearSelection();row.Selected=true;grid.CurrentCell=row.Cells[0];break;}}
 void RenderInventoryTiles(){var rows=inventoryGrid.Rows.Cast<DataGridViewRow>().Where(x=>x.Tag!=null).Select(x=>(Dictionary<string,object>)x.Tag);inventoryBoard.SetRows(rows,"template","container","amount");}
}
