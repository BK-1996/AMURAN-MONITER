using System;
using System.Collections;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Net.WebSockets;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Documents;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Shapes;
using System.Windows.Threading;

namespace AmuranDesktop
{
    public class RemoteControlWindow : Window
    {
        private string _agentId;
        private string _hostname;
        private string _hostIp;
        private readonly ApiClient _api;
        private readonly Func<string, object, Task> _sendInputWs;
        private readonly Action _onClosedCb;

        private bool _controlMode;
        private bool _inputPaused;
        private bool _isFullscreen;
        private readonly Image _screenImg;
        private readonly TextBlock _hostLabel;
        private readonly TextBlock _modeBadgeText;
        private readonly Border _modeBadgeBorder;
        private readonly Button _toggleModeBtn;
        private readonly Button _pauseBtn;
        private DateTime _lastMoveUtc = DateTime.MinValue;

        public string AgentId { get { return _agentId; } }
        public string HostIp { get { return _hostIp; } }
        public bool IsControlMode { get { return _controlMode; } }

        public RemoteControlWindow(string agentId, string hostname, string hostIp, bool initialControl, ApiClient api, BitmapImage initialFrame, Func<string, object, Task> sendInputWs, Action onClosedCb)
        {
            _agentId = agentId;
            _hostname = string.IsNullOrEmpty(hostname) ? agentId : hostname;
            _hostIp = hostIp ?? "";
            _controlMode = initialControl;
            _api = api;
            _sendInputWs = sendInputWs;
            _onClosedCb = onClosedCb;

            Title = (initialControl ? "Remote Control — " : "Remote View — ") + _hostname;
            Width = 1140;
            Height = 760;
            WindowStartupLocation = WindowStartupLocation.CenterScreen;
            Background = Theme.BrushFrom("#020403");
            Foreground = Theme.Text;
            NativeUI.ApplyDarkTitleBar(this);

            var root = new Grid { Background = Theme.BrushFrom("#020403") };
            var viewHost = new Grid { Background = Theme.BrushFrom("#020403"), ClipToBounds = true };
            _screenImg = new Image { Stretch = Stretch.Uniform, Focusable = true };
            if (initialFrame != null) _screenImg.Source = initialFrame;
            RenderOptions.SetBitmapScalingMode(_screenImg, BitmapScalingMode.HighQuality);
            viewHost.Children.Add(_screenImg);
            root.Children.Add(viewHost);

            var hdr = new Border
            {
                Background = Theme.BrushFrom("#D908100C"),
                BorderBrush = Theme.BrushFrom("#4010B981"),
                BorderThickness = new Thickness(1),
                CornerRadius = new CornerRadius(14),
                Padding = new Thickness(12, 6, 10, 6),
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Top,
                Margin = new Thickness(12, 10, 12, 0)
            };
            var hdrRow = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            _hostLabel = new TextBlock { Text = _hostname, FontWeight = FontWeights.Bold, FontSize = 13.5, Margin = new Thickness(0, 0, 8, 0), VerticalAlignment = VerticalAlignment.Center };
            hdrRow.Children.Add(_hostLabel);
            _modeBadgeBorder = NativeUI.MakeBadge(Icons.Shield, "VIEW ONLY", "warn", out _modeBadgeText);
            _modeBadgeBorder.Margin = new Thickness(0, 0, 8, 0);
            hdrRow.Children.Add(_modeBadgeBorder);

            _toggleModeBtn = NativeUI.MakeButton(Icons.Cursor, "Control", "primary", (s, e) => { _controlMode = !_controlMode; UpdateHeader(); FocusImage(); });
            _pauseBtn = NativeUI.MakeButton(Icons.Pause, "Pause Input", "normal", (s, e) => { _inputPaused = !_inputPaused; UpdateHeader(); });
            hdrRow.Children.Add(_toggleModeBtn);
            hdrRow.Children.Add(_pauseBtn);
            hdrRow.Children.Add(MasterConsoleWindow.MakeDropdownButton(Icons.Keyboard, "Keys", "normal", new KeyValuePair<string, Action>[]
            {
                new KeyValuePair<string, Action>("Esc", () => SendCombo(new int[] { 27 })),
                new KeyValuePair<string, Action>("Alt + Tab", () => SendCombo(new int[] { 18, 9 })),
                new KeyValuePair<string, Action>("Win + D (Desktop)", () => SendCombo(new int[] { 91, 68 })),
                new KeyValuePair<string, Action>("Ctrl + C", () => SendCombo(new int[] { 17, 67 })),
                new KeyValuePair<string, Action>("Ctrl + V", () => SendCombo(new int[] { 17, 86 })),
                new KeyValuePair<string, Action>("Type Text...", () => PromptTypeText())
            }));
            hdrRow.Children.Add(NativeUI.MakeButton(Icons.Camera, "Snap", "normal", async (s, e) =>
            {
                await _api.PostJson("/api/feature", new Dictionary<string, object>
                {
                    { "agent_ids", new object[] { _agentId } },
                    { "feature_uid", "d5ee3aac-2a87-4d05-b827-0c20344490bd" },
                    { "action", "start" }
                });
            }));
            Button qualityBtn = null;
            Action<string, string> applyQuality = async (qMode, qLabel) =>
            {
                if (qualityBtn != null) NativeUI.SetButtonContent(qualityBtn, Icons.Eye, "Quality: " + qLabel, Theme.Text);
                await _api.PostJson("/api/feature", new Dictionary<string, object>
                {
                    { "agent_ids", new object[] { _agentId } },
                    { "feature_uid", _controlMode ? "ca00ad68-1709-4abe-85e2-48dff6ccf8a2" : "a18e545b-1321-4d4e-ac34-adc421c6e9c8" },
                    { "action", "start" },
                    { "arguments", new Dictionary<string, object> { { "quality_mode", qMode } } }
                });
            };
            qualityBtn = MasterConsoleWindow.MakeDropdownButton(Icons.Eye, "Quality: Auto", "normal", new KeyValuePair<string, Action>[]
            {
                new KeyValuePair<string, Action>("Auto (Adaptive)", () => applyQuality("auto", "Auto")),
                new KeyValuePair<string, Action>("High (HD)", () => applyQuality("high", "High")),
                new KeyValuePair<string, Action>("Medium (480p)", () => applyQuality("medium", "Med")),
                new KeyValuePair<string, Action>("Low (Slow Network)", () => applyQuality("low", "Low"))
            });
            hdrRow.Children.Add(qualityBtn);
            hdrRow.Children.Add(NativeUI.MakeButton(Icons.Monitor, "Fullscreen", "normal", (s, e) => ToggleFullscreen()));
            hdrRow.Children.Add(NativeUI.MakeButton(Icons.Close, "Close", "danger", (s, e) => Close()));
            hdr.Child = hdrRow;
            root.Children.Add(hdr);
            Content = root;

            _screenImg.MouseMove += ScreenImg_MouseMove;
            _screenImg.MouseDown += ScreenImg_MouseDown;
            _screenImg.MouseUp += ScreenImg_MouseUp;
            _screenImg.MouseWheel += ScreenImg_MouseWheel;
            _screenImg.PreviewKeyDown += ScreenImg_PreviewKeyDown;
            _screenImg.PreviewKeyUp += ScreenImg_PreviewKeyUp;

            KeyDown += (s, e) => { if (e.Key == Key.F11) ToggleFullscreen(); };
            Closed += (s, e) => { if (_onClosedCb != null) _onClosedCb(); };
            Loaded += (s, e) => { UpdateHeader(); FocusImage(); };
        }

        private void FocusImage() { _screenImg.Focus(); Keyboard.Focus(_screenImg); }

        private void ToggleFullscreen()
        {
            _isFullscreen = !_isFullscreen;
            WindowStyle = _isFullscreen ? WindowStyle.None : WindowStyle.SingleBorderWindow;
            WindowState = _isFullscreen ? WindowState.Maximized : WindowState.Normal;
        }

        private void UpdateHeader()
        {
            Title = (_controlMode ? "Remote Control — " : "Remote View — ") + _hostname;
            _modeBadgeText.Text = _inputPaused ? "INPUT PAUSED" : (_controlMode ? "FULL CONTROL" : "VIEW ONLY");
            if (_controlMode && !_inputPaused)
            {
                _modeBadgeBorder.Background = Theme.BrushFrom("#0E261C");
                _modeBadgeBorder.BorderBrush = Theme.BrushFrom("#1F5C41");
                _modeBadgeText.Foreground = Theme.BrushFrom("#34D399");
                NativeUI.SetButtonContent(_toggleModeBtn, Icons.Eye, "Switch to View Only", Theme.AccentDarkText);
                _screenImg.Cursor = Cursors.Cross;
            }
            else
            {
                _modeBadgeBorder.Background = Theme.WarnBg;
                _modeBadgeBorder.BorderBrush = Theme.WarnBorder;
                _modeBadgeText.Foreground = Theme.WarnText;
                NativeUI.SetButtonContent(_toggleModeBtn, Icons.Cursor, "Enable Control", Theme.AccentDarkText);
                _screenImg.Cursor = Cursors.Arrow;
            }
            NativeUI.SetButtonContent(_pauseBtn, _inputPaused ? Icons.Play : Icons.Pause, _inputPaused ? "Resume Input" : "Pause Input", Theme.Text);
        }

        public void SetFrame(BitmapImage img)
        {
            _screenImg.Source = img;
        }

        public void ReuseForSession(string agentId, string hostname, string hostIp, bool controlMode, BitmapImage img)
        {
            if (!string.IsNullOrEmpty(agentId)) _agentId = agentId;
            if (!string.IsNullOrEmpty(hostname))
            {
                _hostname = hostname;
                _hostLabel.Text = _hostname;
            }
            if (!string.IsNullOrEmpty(hostIp)) _hostIp = hostIp;
            _controlMode = controlMode;
            if (img != null) _screenImg.Source = img;
            UpdateHeader();
            if (WindowState == WindowState.Minimized) WindowState = WindowState.Normal;
            Activate();
            FocusImage();
        }

        private bool CanSendInput() { return _controlMode && !_inputPaused; }

        private Point NormPt(MouseEventArgs e)
        {
            Point pt = e.GetPosition(_screenImg);
            double w = _screenImg.ActualWidth;
            double h = _screenImg.ActualHeight;
            if (w <= 1 || h <= 1) return new Point(0, 0);
            return new Point(Math.Max(0, Math.Min(1, pt.X / w)), Math.Max(0, Math.Min(1, pt.Y / h)));
        }

        private async void ScreenImg_MouseMove(object sender, MouseEventArgs e)
        {
            if (!CanSendInput()) return;
            var now = DateTime.UtcNow;
            if ((now - _lastMoveUtc).TotalMilliseconds < 35) return;
            _lastMoveUtc = now;
            Point pt = NormPt(e);
            await _sendInputWs(_agentId, new Dictionary<string, object> { { "kind", "mouse_move" }, { "x", pt.X }, { "y", pt.Y } });
        }

        private async void ScreenImg_MouseDown(object sender, MouseButtonEventArgs e)
        {
            FocusImage();
            if (!CanSendInput()) return;
            Point pt = NormPt(e);
            string btn = e.ChangedButton == MouseButton.Right ? "right" : (e.ChangedButton == MouseButton.Middle ? "middle" : "left");
            await _sendInputWs(_agentId, new Dictionary<string, object> { { "kind", "mouse_down" }, { "button", btn }, { "x", pt.X }, { "y", pt.Y } });
        }

        private async void ScreenImg_MouseUp(object sender, MouseButtonEventArgs e)
        {
            if (!CanSendInput()) return;
            Point pt = NormPt(e);
            string btn = e.ChangedButton == MouseButton.Right ? "right" : (e.ChangedButton == MouseButton.Middle ? "middle" : "left");
            await _sendInputWs(_agentId, new Dictionary<string, object> { { "kind", "mouse_up" }, { "button", btn }, { "x", pt.X }, { "y", pt.Y } });
        }

        private async void ScreenImg_MouseWheel(object sender, MouseWheelEventArgs e)
        {
            if (!CanSendInput()) return;
            e.Handled = true;
            await _sendInputWs(_agentId, new Dictionary<string, object> { { "kind", "mouse_wheel" }, { "delta", e.Delta } });
        }

        private async void ScreenImg_PreviewKeyDown(object sender, KeyEventArgs e)
        {
            if (!CanSendInput()) return;
            e.Handled = true;
            Key realKey = (e.Key == Key.System) ? e.SystemKey : e.Key;
            int vk = KeyInterop.VirtualKeyFromKey(realKey);
            await _sendInputWs(_agentId, new Dictionary<string, object> { { "kind", "key_down" }, { "key_code", vk } });
        }

        private async void ScreenImg_PreviewKeyUp(object sender, KeyEventArgs e)
        {
            if (!CanSendInput()) return;
            e.Handled = true;
            Key realKey = (e.Key == Key.System) ? e.SystemKey : e.Key;
            int vk = KeyInterop.VirtualKeyFromKey(realKey);
            await _sendInputWs(_agentId, new Dictionary<string, object> { { "kind", "key_up" }, { "key_code", vk } });
        }

        private async void SendCombo(int[] vks)
        {
            if (!CanSendInput()) return;
            await _sendInputWs(_agentId, new Dictionary<string, object> { { "kind", "key_combo" }, { "combo", vks } });
            FocusImage();
        }

        private async void PromptTypeText()
        {
            if (!CanSendInput()) return;
            string txt = NativeUI.ShowPromptDialog(this, "Type Text Remotely", "Enter text to type onto the remote Student PC:");
            if (!string.IsNullOrEmpty(txt))
            {
                await _sendInputWs(_agentId, new Dictionary<string, object> { { "kind", "text" }, { "text", txt } });
            }
            FocusImage();
        }
    }

    public class MasterConsoleWindow : Window
    {
        private readonly string _baseDir;
        private readonly string _role;
        private readonly ApiClient _api;
        private readonly Uri _wsUri;

        private readonly Dictionary<string, Dictionary<string, object>> _agents = new Dictionary<string, Dictionary<string, object>>();
        private readonly Dictionary<string, BitmapImage> _frames = new Dictionary<string, BitmapImage>();
        private readonly Dictionary<string, BitmapImage> _pendingUiFrames = new Dictionary<string, BitmapImage>();
        private readonly object _frameCoalesceLock = new object();
        private int _frameFlushPending = 0;
        private readonly HashSet<string> _selected = new HashSet<string>();
        private readonly Dictionary<string, Border> _cardMap = new Dictionary<string, Border>();
        private readonly HashSet<string> _seenPermIds = new HashSet<string>();
        private System.Windows.Forms.NotifyIcon _trayIcon;
        private bool _trayHintShown = false;

        private string _locationFilter = "ALL";
        private double _cardWidth = 300;
        private bool _demoActive;
        private string _installRole = "master";

        private ClientWebSocket _ws;
        private RemoteControlWindow _remoteWin;

        private readonly Border _relayBadge;
        private readonly TextBlock _relayBadgeText;
        private readonly TextBlock _keyBadgeText;
        private readonly Border _tsBadge;
        private readonly TextBlock _tsBadgeText;
        private readonly Button _bothModeBtn;
        private readonly Button _bothQuickPauseBtn;
        private bool _selfSharingPaused;
        private readonly Button _demoBtn;
        private readonly TextBox _searchBox;
        private readonly StackPanel _locationPills;
        private readonly TextBlock _selSummaryText;
        private readonly Border _emptyMonitorBox;
        private readonly WrapPanel _computerGrid;
        private readonly TextBlock _toastText;
        private readonly Border _toastBox;

        public MasterConsoleWindow(string baseDir, string role, int masterPort)
        {
            _baseDir = baseDir;
            _role = role;
            _api = new ApiClient("http://127.0.0.1:" + masterPort);
            _wsUri = new Uri("ws://127.0.0.1:" + masterPort + "/ws/ui");

            Title = "AMURAN Monitor — Master Console";
            Width = 1340;
            Height = 840;
            MinWidth = 960;
            MinHeight = 620;
            WindowStartupLocation = WindowStartupLocation.CenterScreen;
            Background = Theme.Bg;
            Foreground = Theme.Text;
            NativeUI.ApplyDarkTitleBar(this);
            NativeUI.ApplyWindowIcon(this, System.IO.Path.Combine(baseDir, "ui", "assets", "amuran.ico"));

            var shell = new DockPanel();

            // HEADER
            var header = new Border { Background = Theme.Panel, BorderBrush = Theme.Border, BorderThickness = new Thickness(0, 0, 0, 1), Padding = new Thickness(18, 10, 18, 10) };
            var hdrDock = new DockPanel();

            var rightTabs = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            _bothModeBtn = NativeUI.MakeButton(Icons.Users, "Student Self-Mode", "normal", (s, e) => OpenBothPrivacyModal(), "Control Parent Master consent on this Dual-Role PC");
            _bothModeBtn.Visibility = Visibility.Collapsed;
            _bothQuickPauseBtn = NativeUI.MakeButton(Icons.Pause, "Pause Sharing", "normal", async (s, e) => await ToggleQuickBothPauseAsync(), "1-click Pause / Resume screen sharing to Parent Master");
            _bothQuickPauseBtn.Visibility = Visibility.Collapsed;
            rightTabs.Children.Add(_bothQuickPauseBtn);
            rightTabs.Children.Add(_bothModeBtn);
            rightTabs.Children.Add(NativeUI.MakeButton(Icons.Gear, "AMURAN Configurator", "normal", (s, e) => OpenConfiguratorApp(), "Open AMURAN Configurator (Keys, Onboarding, Relay, Defaults)"));
            rightTabs.Children.Add(NativeUI.MakeButton(Icons.Info, "About", "normal", (s, e) => ShowAboutModal()));
            DockPanel.SetDock(rightTabs, Dock.Right);
            hdrDock.Children.Add(rightTabs);

            var brandLeft = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            var logoBmp = NativeUI.LoadPng(System.IO.Path.Combine(baseDir, "ui", "assets", "amuran-logo.png"));
            if (logoBmp != null)
            {
                brandLeft.Children.Add(new Image { Source = logoBmp, Width = 34, Height = 34, Margin = new Thickness(0, 0, 10, 0) });
            }
            var titles = new StackPanel { Margin = new Thickness(0, 0, 14, 0), VerticalAlignment = VerticalAlignment.Center };
            titles.Children.Add(new TextBlock { Text = "AMURAN Monitor", FontSize = 15.5, FontWeight = FontWeights.Bold, Foreground = Theme.Text });
            titles.Children.Add(new TextBlock { Text = "Classroom & Remote Endpoint Suite", FontSize = 11, Foreground = Theme.Muted });
            brandLeft.Children.Add(titles);

            _relayBadge = NativeUI.MakeBadge(Icons.Relay, "Relay: Offline", "warn", out _relayBadgeText);
            brandLeft.Children.Add(_relayBadge);
            brandLeft.Children.Add(NativeUI.MakeBadge(Icons.Key, "Key: None", "neutral", out _keyBadgeText));
            TextBlock e2eeDummy;
            brandLeft.Children.Add(NativeUI.MakeBadge(Icons.Lock, "E2EE: AES-256-GCM", "ok", out e2eeDummy));
            _tsBadge = NativeUI.MakeBadge(Icons.Mesh, "Tailscale", "ok", out _tsBadgeText);
            _tsBadge.Visibility = Visibility.Collapsed;
            brandLeft.Children.Add(_tsBadge);
            hdrDock.Children.Add(brandLeft);
            header.Child = hdrDock;
            DockPanel.SetDock(header, Dock.Top);
            shell.Children.Add(header);

            // STREAMLINED CINEMA TOOLBAR RIBBON
            var toolbar = new Border { Background = Theme.Panel2, BorderBrush = Theme.Border, BorderThickness = new Thickness(0, 0, 0, 1), Padding = new Thickness(18, 7, 18, 4) };
            var tbWrap = new WrapPanel { VerticalAlignment = VerticalAlignment.Center };
            tbWrap.Children.Add(NativeUI.MakeButton(Icons.CheckSquare, "Select All", "normal", (s, e) => SelectAll()));
            tbWrap.Children.Add(NativeUI.MakeButton(Icons.ClearSquare, "Clear", "normal", (s, e) => ClearSelection()));
            AddSep(tbWrap);
            tbWrap.Children.Add(NativeUI.MakeButton(Icons.Eye, "View Only", "normal", (s, e) => OpenRemote(false)));
            tbWrap.Children.Add(NativeUI.MakeButton(Icons.Cursor, "Remote Control", "primary", (s, e) => OpenRemote(true)));
            _demoBtn = NativeUI.MakeButton(Icons.Play, "Start Demo", "normal", (s, e) => ToggleDemo());
            tbWrap.Children.Add(_demoBtn);
            AddSep(tbWrap);
            tbWrap.Children.Add(MakeDropdownButton(Icons.Lock, "Classroom ▾", "normal", new KeyValuePair<string, Action>[]
            {
                new KeyValuePair<string, Action>("Lock Student Screen", () => SendFeature("ccb535a2-1d24-4cc1-a709-8b47d2b2ac79", "start")),
                new KeyValuePair<string, Action>("Unlock Student Screen", () => SendFeature("ccb535a2-1d24-4cc1-a709-8b47d2b2ac79", "stop")),
                new KeyValuePair<string, Action>("Send Message...", () => PromptMessage()),
                new KeyValuePair<string, Action>("Identify Student", () => SendFeature("7310707d-3918-460d-a949-b060bcc4074e", "start")),
                new KeyValuePair<string, Action>("Take Screenshot", () => SendFeature("d5ee3aac-2a87-4d05-b827-0c20344490bd", "start"))
            }));
            tbWrap.Children.Add(MakeDropdownButton(Icons.Terminal, "Apps & Files ▾", "normal", new KeyValuePair<string, Action>[]
            {
                new KeyValuePair<string, Action>("Start App...", () => PromptStartApp()),
                new KeyValuePair<string, Action>("Open Website URL...", () => PromptOpenUrl()),
                new KeyValuePair<string, Action>("Send File...", () => SendFile()),
                new KeyValuePair<string, Action>("Collect File...", () => PromptCollectFile())
            }));
            tbWrap.Children.Add(MakeDropdownButton(Icons.Power, "Power ▾", "normal", new KeyValuePair<string, Action>[]
            {
                new KeyValuePair<string, Action>("Power On (Wake-on-LAN)", () => SendFeature("f483c659-b5e7-4dbc-bd91-2c9403e70ebd", "start")),
                new KeyValuePair<string, Action>("Log Off User", () => SendFeature("7311d43d-ab53-439e-a03a-8cb25f7ed526", "start")),
                new KeyValuePair<string, Action>("Reboot PC", () => SendFeature("4f7d98f0-395a-4fff-b968-e49b8d0f748c", "start")),
                new KeyValuePair<string, Action>("Shut Down PC", () => SendFeature("6f5a27a0-0e2f-496e-afcc-7aae62eede10", "start"))
            }));
            tbWrap.Children.Add(MakeDropdownButton(Icons.Globe, "Network & Agent ▾", "normal", new KeyValuePair<string, Action>[]
            {
                new KeyValuePair<string, Action>("Any Network (Auto WAN+LAN)", () => SendFeature("c8e12a90-4a11-4f5c-b9e2-119988776602", "start", new Dictionary<string, object> { { "mode", "auto" } })),
                new KeyValuePair<string, Action>("LAN Only Mode", () => SendFeature("c8e12a90-4a11-4f5c-b9e2-119988776602", "start", new Dictionary<string, object> { { "mode", "lan_only" } })),
                new KeyValuePair<string, Action>("Stop Student Monitoring", () => StopAgentAction())
            }));
            toolbar.Child = tbWrap;
            DockPanel.SetDock(toolbar, Dock.Top);
            shell.Children.Add(toolbar);

            // FILTER BAR
            var filterBar = new Border { Background = Theme.BrushFrom("#070C0A"), BorderBrush = Theme.Border, BorderThickness = new Thickness(0, 0, 0, 1), Padding = new Thickness(18, 7, 18, 7) };
            var fDock = new DockPanel();
            var rightFilter = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            var selPill = NativeUI.MakeBadge(Icons.CheckSquare, "0 selected · 0 online", "neutral", out _selSummaryText);
            rightFilter.Children.Add(selPill);
            rightFilter.Children.Add(new TextBlock { Text = "Card Size", Foreground = Theme.Muted, FontSize = 11.5, VerticalAlignment = VerticalAlignment.Center, Margin = new Thickness(8, 0, 6, 0) });
            var slider = new Slider { Minimum = 200, Maximum = 460, Value = 300, Width = 110, VerticalAlignment = VerticalAlignment.Center };
            slider.ValueChanged += (s, e) => { _cardWidth = slider.Value; RenderGrid(); };
            rightFilter.Children.Add(slider);
            DockPanel.SetDock(rightFilter, Dock.Right);
            fDock.Children.Add(rightFilter);

            var leftFilter = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            _searchBox = NativeUI.MakeTextBox("Filter by PC name, user, IP, or location...", 240);
            _searchBox.Margin = new Thickness(0, 0, 10, 0);
            _searchBox.TextChanged += (s, e) => RenderGrid();
            leftFilter.Children.Add(_searchBox);
            _locationPills = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center, Margin = new Thickness(0, 0, 8, 0) };
            leftFilter.Children.Add(_locationPills);
            var scanBtn = NativeUI.MakeButton(Icons.Scan, "Scan LAN", "normal", async (s, e) => await ScanLanAsync());
            scanBtn.Margin = new Thickness(0);
            leftFilter.Children.Add(scanBtn);
            fDock.Children.Add(leftFilter);
            filterBar.Child = fDock;
            DockPanel.SetDock(filterBar, Dock.Top);
            shell.Children.Add(filterBar);

            // FOOTER
            var footer = new Border { Background = Theme.Panel, BorderBrush = Theme.Border, BorderThickness = new Thickness(0, 1, 0, 0), Padding = new Thickness(18, 6, 18, 6) };
            var footDock = new DockPanel();
            var wm = new Border { Background = Theme.AccentDim, BorderBrush = Theme.BrushFrom("#4010B981"), BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(4), Padding = new Thickness(8, 2, 8, 2) };
            wm.Child = new TextBlock { Text = "DEVELOPED BY BK", Foreground = Theme.BrushFrom("#34D399"), FontSize = 11, FontWeight = FontWeights.Bold };
            DockPanel.SetDock(wm, Dock.Right);
            footDock.Children.Add(wm);

            var footTxt = new TextBlock { Foreground = Theme.Muted, FontSize = 11.5, VerticalAlignment = VerticalAlignment.Center };
            footTxt.Inlines.Add("AMURAN Monitor v3.1 (Native Desktop) · Reference Architecture: ");
            var hl = new Hyperlink(new Run("Veyon (GPLv2)")) { NavigateUri = new Uri("https://github.com/veyon/veyon"), Foreground = Theme.Accent };
            hl.RequestNavigate += (s, e) => NativeUI.OpenExternalUrl(e.Uri.AbsoluteUri);
            footTxt.Inlines.Add(hl);
            footDock.Children.Add(footTxt);
            footer.Child = footDock;
            DockPanel.SetDock(footer, Dock.Bottom);
            shell.Children.Add(footer);

            // MAIN CANVAS + TOAST OVERLAY
            var mainHost = new Grid { Margin = new Thickness(16) };
            var scroller = new ScrollViewer { VerticalScrollBarVisibility = ScrollBarVisibility.Auto };
            _computerGrid = new WrapPanel { Orientation = Orientation.Horizontal };
            scroller.Content = _computerGrid;
            mainHost.Children.Add(scroller);

            _emptyMonitorBox = new Border
            {
                Background = Theme.Panel,
                BorderBrush = Theme.Border,
                BorderThickness = new Thickness(1),
                CornerRadius = new CornerRadius(12),
                Padding = new Thickness(40),
                VerticalAlignment = VerticalAlignment.Center,
                HorizontalAlignment = HorizontalAlignment.Center,
                MaxWidth = 640
            };
            var emptyStack = new StackPanel { HorizontalAlignment = HorizontalAlignment.Center };
            var heroBadge = new Border { Width = 58, Height = 58, CornerRadius = new CornerRadius(14), Background = Theme.AccentDim, BorderBrush = Theme.BorderHi, BorderThickness = new Thickness(1), Margin = new Thickness(0, 0, 0, 14), HorizontalAlignment = HorizontalAlignment.Center };
            heroBadge.Child = Icons.Path(Icons.Monitor, Theme.Accent, 28);
            emptyStack.Children.Add(heroBadge);
            emptyStack.Children.Add(new TextBlock { Text = "No Student Endpoints Connected", FontSize = 16, FontWeight = FontWeights.Bold, Foreground = Theme.Text, HorizontalAlignment = HorizontalAlignment.Center, Margin = new Thickness(0, 0, 0, 8) });
            emptyStack.Children.Add(new TextBlock
            {
                Text = "Use AMURAN Configurator to generate your 4096-bit RSA key, configure Tailscale / Cloudflare / LAN settings, and save a password-protected .amuranauth (or .veyonauth) file directly for Student PCs.",
                Foreground = Theme.Muted,
                FontSize = 13,
                TextAlignment = TextAlignment.Center,
                TextWrapping = TextWrapping.Wrap,
                Margin = new Thickness(0, 0, 0, 18)
            });
            var emptyBtns = new StackPanel { Orientation = Orientation.Horizontal, HorizontalAlignment = HorizontalAlignment.Center };
            emptyBtns.Children.Add(NativeUI.MakeButton(Icons.Gear, "Open AMURAN Configurator", "primary", (s, e) => OpenConfiguratorApp()));
            emptyBtns.Children.Add(NativeUI.MakeButton(Icons.Scan, "Scan LAN Endpoints", "normal", async (s, e) => await ScanLanAsync()));
            emptyStack.Children.Add(emptyBtns);
            _emptyMonitorBox.Child = emptyStack;
            mainHost.Children.Add(_emptyMonitorBox);

            _toastBox = new Border
            {
                Background = Theme.Panel2,
                BorderBrush = Theme.Accent,
                BorderThickness = new Thickness(1),
                CornerRadius = new CornerRadius(8),
                Padding = new Thickness(14, 9, 14, 9),
                HorizontalAlignment = HorizontalAlignment.Right,
                VerticalAlignment = VerticalAlignment.Bottom,
                Margin = new Thickness(8),
                Visibility = Visibility.Collapsed
            };
            _toastText = new TextBlock { Foreground = Theme.BrushFrom("#D1FAE5"), FontSize = 12, FontWeight = FontWeights.SemiBold };
            _toastBox.Child = _toastText;
            mainHost.Children.Add(_toastBox);

            shell.Children.Add(mainHost);
            Content = shell;

            KeyDown += (s, e) =>
            {
                if (e.Key == Key.A && (Keyboard.Modifiers & ModifierKeys.Control) == ModifierKeys.Control && !(Keyboard.FocusedElement is TextBox))
                {
                    e.Handled = true;
                    SelectAll();
                }
            };

            var stTimer = new DispatcherTimer { Interval = TimeSpan.FromSeconds(3) };
            stTimer.Tick += async (s, e) =>
            {
                await RefreshStatusAsync();
                await LoadPendingPermissionsAsync();
            };
            stTimer.Start();

            Loaded += async (s, e) =>
            {
                await RefreshStatusAsync();
                await RefreshComputersInitialAsync();
                await LoadPendingPermissionsAsync();
                StartWsLoop();
                try { await _api.PostJson("/api/computers/scan", new Dictionary<string, object>()); } catch { }
            };

            SetupTrayIcon();
        }

        private void SetupTrayIcon()
        {
            try
            {
                string icoPath = System.IO.Path.Combine(_baseDir, "ui", "assets", "amuran.ico");
                System.Drawing.Icon trayIco = File.Exists(icoPath)
                    ? new System.Drawing.Icon(icoPath)
                    : System.Drawing.SystemIcons.Application;
                var menu = new System.Windows.Forms.ContextMenuStrip();
                menu.Items.Add("Open AMURAN Monitor", null, (s, e) => RestoreFromTray());
                menu.Items.Add("Open Configurator", null, (s, e) => Dispatcher.BeginInvoke(new Action(OpenConfiguratorApp)));
                if (_role == "both")
                {
                    menu.Items.Add("Toggle Pause Sharing (Both Mode)", null, (s, e) => Dispatcher.BeginInvoke(new Action(async () => await ToggleQuickBothPauseAsync())));
                }
                menu.Items.Add(new System.Windows.Forms.ToolStripSeparator());
                menu.Items.Add("Exit AMURAN Monitor", null, (s, e) => Dispatcher.BeginInvoke(new Action(() => Close())));

                _trayIcon = new System.Windows.Forms.NotifyIcon
                {
                    Icon = trayIco,
                    Text = "AMURAN Monitor — Master Console",
                    Visible = true,
                    ContextMenuStrip = menu
                };
                _trayIcon.DoubleClick += (s, e) => RestoreFromTray();
            }
            catch { }

            StateChanged += (s, e) =>
            {
                if (WindowState == WindowState.Minimized && _trayIcon != null)
                {
                    ShowInTaskbar = false;
                    Hide();
                    if (!_trayHintShown)
                    {
                        _trayHintShown = true;
                        try { _trayIcon.ShowBalloonTip(2000, "AMURAN Monitor", "Minimized to system tray. Double-click icon to restore.", System.Windows.Forms.ToolTipIcon.Info); } catch { }
                    }
                }
            };
            Closed += (s, e) =>
            {
                if (_trayIcon != null)
                {
                    _trayIcon.Visible = false;
                    _trayIcon.Dispose();
                    _trayIcon = null;
                }
            };
        }

        private void RestoreFromTray()
        {
            Dispatcher.BeginInvoke(new Action(() =>
            {
                Show();
                ShowInTaskbar = true;
                WindowState = WindowState.Normal;
                Activate();
            }));
        }

        public static Button MakeDropdownButton(string iconData, string text, string kind, KeyValuePair<string, Action>[] items)
        {
            Button btn = null;
            btn = NativeUI.MakeButton(iconData, text, kind, (s, e) =>
            {
                var cm = new ContextMenu
                {
                    Background = Theme.Panel,
                    Foreground = Theme.Text,
                    BorderBrush = Theme.BorderHi,
                    BorderThickness = new Thickness(1),
                    Padding = new Thickness(4)
                };
                const string miStyleXaml = @"
<Style xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation'
       xmlns:x='http://schemas.microsoft.com/winfx/2006/xaml'
       TargetType='MenuItem'>
  <Setter Property='Foreground' Value='#ECFDF5'/>
  <Setter Property='Background' Value='#0B110E'/>
  <Setter Property='Padding' Value='10,7'/>
  <Setter Property='Template'>
    <Setter.Value>
      <ControlTemplate TargetType='MenuItem'>
        <Border x:Name='Bd' Background='{TemplateBinding Background}' CornerRadius='5' Padding='{TemplateBinding Padding}'>
          <ContentPresenter ContentSource='Header' TextElement.Foreground='{TemplateBinding Foreground}'/>
        </Border>
        <ControlTemplate.Triggers>
          <Trigger Property='IsHighlighted' Value='True'>
            <Setter TargetName='Bd' Property='Background' Value='#162B20'/>
            <Setter Property='Foreground' Value='#34D399'/>
          </Trigger>
        </ControlTemplate.Triggers>
      </ControlTemplate>
    </Setter.Value>
  </Setter>
</Style>";
                var miStyle = (Style)System.Windows.Markup.XamlReader.Parse(miStyleXaml);
                foreach (var kv in items)
                {
                    var act = kv.Value;
                    var mi = new MenuItem { Header = kv.Key, Style = miStyle };
                    mi.Click += (ms, me) => act();
                    cm.Items.Add(mi);
                }
                cm.PlacementTarget = btn;
                cm.Placement = System.Windows.Controls.Primitives.PlacementMode.Bottom;
                cm.IsOpen = true;
            });
            return btn;
        }

        private static void AddSep(WrapPanel p)
        {
            p.Children.Add(new Border { Width = 1, Height = 22, Background = Theme.Border, Margin = new Thickness(4, 0, 8, 4) });
        }

        private void ShowToast(string msg)
        {
            _toastText.Text = msg;
            _toastBox.Visibility = Visibility.Visible;
            var t = new DispatcherTimer { Interval = TimeSpan.FromSeconds(3.5) };
            t.Tick += (s, e) => { t.Stop(); _toastBox.Visibility = Visibility.Collapsed; };
            t.Start();
        }

        private void OpenConfiguratorApp()
        {
            string cfgExe = System.IO.Path.Combine(_baseDir, "AMURAN-Configurator.exe");
            if (File.Exists(cfgExe))
            {
                Process.Start(new ProcessStartInfo { FileName = cfgExe, WorkingDirectory = _baseDir });
            }
            else
            {
                ShowToast("AMURAN-Configurator.exe not found in install folder.");
            }
        }

        private void ShowAboutModal()
        {
            var dlg = new Window
            {
                Title = "About AMURAN Monitor v3.1",
                Width = 560,
                Height = 400,
                Owner = this,
                WindowStartupLocation = WindowStartupLocation.CenterOwner,
                Background = Theme.Bg,
                Foreground = Theme.Text,
                ResizeMode = ResizeMode.NoResize
            };
            NativeUI.ApplyDarkTitleBar(dlg);
            dlg.Icon = this.Icon;

            var sp = new StackPanel { Margin = new Thickness(22) };
            var hdr = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 0, 0, 14) };
            var bmp = NativeUI.LoadPng(System.IO.Path.Combine(_baseDir, "ui", "assets", "amuran-logo.png"));
            if (bmp != null) hdr.Children.Add(new Image { Source = bmp, Width = 48, Height = 48, Margin = new Thickness(0, 0, 14, 0) });
            var htxt = new StackPanel { VerticalAlignment = VerticalAlignment.Center };
            htxt.Children.Add(new TextBlock { Text = "AMURAN Monitor v3.1 (Native Desktop App)", FontSize = 16, FontWeight = FontWeights.Bold });
            htxt.Children.Add(new TextBlock { Text = "Acting Developer: BK", Foreground = Theme.Accent, FontSize = 13, FontWeight = FontWeights.SemiBold });
            hdr.Children.Add(htxt);
            sp.Children.Add(hdr);

            var desc = new TextBlock { TextWrapping = TextWrapping.Wrap, FontSize = 13, Foreground = Theme.Text, Margin = new Thickness(0, 0, 0, 10) };
            desc.Inlines.Add("Clean-room Go + Native Windows Desktop reimplementation of classroom monitoring inspired by and compatible with Veyon (");
            var hl = new Hyperlink(new Run("https://github.com/veyon/veyon")) { NavigateUri = new Uri("https://github.com/veyon/veyon"), Foreground = Theme.Accent };
            hl.RequestNavigate += (s, e) => NativeUI.OpenExternalUrl(e.Uri.AbsoluteUri);
            desc.Inlines.Add(hl);
            desc.Inlines.Add(", GPLv2).");
            sp.Children.Add(desc);

            string[] bullets = new string[] {
                "• Standalone Native Windows Desktop App (no browser tabs or Edge needed)",
                "• Cross-ISP Relay with permission-gated Tailscale & Cloudflare automation",
                "• ECDH P-256 + AES-256-GCM E2EE + unique per-room HMAC admission isolation",
                "• Native .amuranauth primary onboarding + .veyonauth & Veyon PEM compatibility",
                "• Dual-Master support, Task Manager watchdog recovery & Protected Uninstaller"
            };
            foreach (string b in bullets)
            {
                sp.Children.Add(new TextBlock { Text = b, Foreground = Theme.Muted, FontSize = 12.5, Margin = new Thickness(0, 3, 0, 3) });
            }
            var closeRow = new StackPanel { Orientation = Orientation.Horizontal, HorizontalAlignment = HorizontalAlignment.Right, Margin = new Thickness(0, 18, 0, 0) };
            closeRow.Children.Add(NativeUI.MakeButton(Icons.Close, "Close", "primary", (s, e) => dlg.Close()));
            sp.Children.Add(closeRow);
            dlg.Content = sp;
            dlg.ShowDialog();
        }

        private async void OpenBothPrivacyModal()
        {
            var statusMap = await _api.GetJson("/api/both-privacy");
            var dlg = new Window
            {
                Title = "Student Self-Mode (Both Role Privacy Controls)",
                Width = 500,
                Height = 350,
                Owner = this,
                WindowStartupLocation = WindowStartupLocation.CenterOwner,
                Background = Theme.Bg,
                Foreground = Theme.Text,
                ResizeMode = ResizeMode.NoResize
            };
            NativeUI.ApplyDarkTitleBar(dlg);
            dlg.Icon = this.Icon;

            var sp = new StackPanel { Margin = new Thickness(20) };
            bool online = ApiClient.Bool(statusMap, "agent_online", false);
            sp.Children.Add(new TextBlock
            {
                Text = online
                    ? string.Format("Endpoint: {0} | Parent Key: {1}", ApiClient.Str(statusMap, "hostname"), ApiClient.Str(statusMap, "key_name", "None"))
                    : ApiClient.Str(statusMap, "error", "Local Student Agent is not running yet."),
                Foreground = Theme.Muted,
                FontSize = 12.5,
                Margin = new Thickness(0, 0, 0, 12)
            });

            var cbCont = NativeUI.MakeCheckBox("Allow Continuous Screen Monitoring by Parent Master", ApiClient.Bool(statusMap, "continuous_monitor", true));
            var cbPause = NativeUI.MakeCheckBox("Pause Screen Sharing Temporarily", ApiClient.Bool(statusMap, "monitoring_paused", false));
            var cbRemote = NativeUI.MakeCheckBox("Allow Parent Master Remote Control", ApiClient.Bool(statusMap, "allow_remote_control", true));
            sp.Children.Add(cbCont);
            sp.Children.Add(cbPause);
            sp.Children.Add(cbRemote);

            var btns = new StackPanel { Orientation = Orientation.Horizontal, HorizontalAlignment = HorizontalAlignment.Right, Margin = new Thickness(0, 20, 0, 0) };
            btns.Children.Add(NativeUI.MakeButton(Icons.Gear, "Enroll in Configurator", "normal", (s, e) => { dlg.Close(); OpenConfiguratorApp(); }));
            btns.Children.Add(NativeUI.MakeButton(Icons.Check, "Apply Privacy Settings", "primary", async (s, e) =>
            {
                var r = await _api.PostJson("/api/both-privacy", new Dictionary<string, object>
                {
                    { "continuous_monitor", cbCont.IsChecked == true },
                    { "monitoring_paused", cbPause.IsChecked == true },
                    { "allow_remote_control", cbRemote.IsChecked == true }
                });
                ShowToast(ApiClient.Bool(r, "ok", false) ? "Updated Parent Master privacy preferences" : ApiClient.Str(r, "error", "Failed"));
                dlg.Close();
            }));
            sp.Children.Add(btns);
            dlg.Content = sp;
            dlg.ShowDialog();
        }

        private async Task RefreshStatusAsync()
        {
            try
            {
                var d = await _api.GetJson("/api/status");
                _installRole = ApiClient.Str(d, "install_role", _role);
                bool relayOn = ApiClient.Bool(d, "relay_connected", false);
                NativeUI.UpdateBadge(_relayBadge, relayOn ? "Relay: Connected" : "Relay: Offline", relayOn ? "ok" : "warn");

                string ak = ApiClient.Str(d, "active_key");
                _keyBadgeText.Text = string.IsNullOrEmpty(ak) ? "Key: None" : ("Key: " + ak);

                _bothModeBtn.Visibility = (_installRole == "both") ? Visibility.Visible : Visibility.Collapsed;
                _bothQuickPauseBtn.Visibility = (_installRole == "both") ? Visibility.Visible : Visibility.Collapsed;
                if (_installRole == "both") await RefreshBothQuickStateAsync();

                string ts = ApiClient.Str(d, "tailscale_ip");
                if (!string.IsNullOrEmpty(ts))
                {
                    _tsBadgeText.Text = "Tailscale: " + ts;
                    _tsBadge.Visibility = Visibility.Visible;
                }
            }
            catch { }
        }

        private static bool IsVersionBelow21(string ver)
        {
            if (string.IsNullOrEmpty(ver)) return true;
            try
            {
                string clean = ver.TrimStart('v', 'V').Split('-')[0];
                string[] parts = clean.Split('.');
                int maj = parts.Length > 0 ? int.Parse(parts[0]) : 0;
                int min = parts.Length > 1 ? int.Parse(parts[1]) : 0;
                return (maj < 2) || (maj == 2 && min < 1);
            }
            catch { return false; }
        }

        private async Task RefreshBothQuickStateAsync()
        {
            try
            {
                var st = await _api.GetJson("/api/both-privacy");
                if (ApiClient.Bool(st, "agent_online", false))
                {
                    _selfSharingPaused = ApiClient.Bool(st, "monitoring_paused", false) || !ApiClient.Bool(st, "continuous_monitor", true);
                    NativeUI.SetButtonContent(_bothQuickPauseBtn, _selfSharingPaused ? Icons.Play : Icons.Pause,
                        _selfSharingPaused ? "Resume Sharing" : "Pause Sharing",
                        _selfSharingPaused ? Theme.WarnText : Theme.Text);
                }
            }
            catch { }
        }

        private async Task ToggleQuickBothPauseAsync()
        {
            bool nextPause = !_selfSharingPaused;
            var r = await _api.PostJson("/api/both-privacy", new Dictionary<string, object>
            {
                { "monitoring_paused", nextPause },
                { "continuous_monitor", !nextPause }
            });
            if (ApiClient.Bool(r, "ok", false))
            {
                _selfSharingPaused = nextPause;
                ShowToast(nextPause ? "Screen sharing to Parent Master PAUSED" : "Screen sharing to Parent Master RESUMED");
                await RefreshBothQuickStateAsync();
            }
            else
            {
                ShowToast(ApiClient.Str(r, "error", "Local Student Agent offline"));
            }
        }

        private static bool IsNonLoopbackIp(string ip)
        {
            if (string.IsNullOrEmpty(ip)) return false;
            string s = ip.Trim();
            return s != "127.0.0.1" && s != "::1" && s != "0.0.0.0";
        }

        private void UpsertAgentDedup(string id, Dictionary<string, object> data)
        {
            string newIp = ApiClient.Str(data, "local_ip");
            string newTs = ApiClient.Str(data, "tailscale_ip");
            var dupIds = new List<string>();
            foreach (var kv in _agents)
            {
                if (kv.Key == id) continue;
                string oIp = ApiClient.Str(kv.Value, "local_ip");
                string oTs = ApiClient.Str(kv.Value, "tailscale_ip");
                if ((IsNonLoopbackIp(newIp) && newIp == oIp) || (IsNonLoopbackIp(newTs) && newTs == oTs))
                {
                    dupIds.Add(kv.Key);
                }
            }
            foreach (var oldId in dupIds)
            {
                _agents.Remove(oldId);
                if (_frames.ContainsKey(oldId) && !_frames.ContainsKey(id)) _frames[id] = _frames[oldId];
                _frames.Remove(oldId);
                if (_selected.Remove(oldId)) _selected.Add(id);
                if (_remoteWin != null && _remoteWin.AgentId == oldId)
                {
                    BitmapImage curBmp;
                    _frames.TryGetValue(id, out curBmp);
                    _remoteWin.ReuseForSession(id, ApiClient.Str(data, "hostname", id), newIp, _remoteWin.IsControlMode, curBmp);
                }
            }
            _agents[id] = data;
        }

        private async Task RefreshComputersInitialAsync()
        {
            try
            {
                var d = await _api.GetJson("/api/computers");
                object listObj;
                if (d.TryGetValue("agents", out listObj) && listObj is ArrayList)
                {
                    foreach (var item in (ArrayList)listObj)
                    {
                        var a = item as Dictionary<string, object>;
                        if (a != null)
                        {
                            string id = ApiClient.Str(a, "id");
                            if (!string.IsNullOrEmpty(id)) UpsertAgentDedup(id, a);
                        }
                    }
                    RenderGrid();
                }
            }
            catch { }
        }

        private async Task LoadPendingPermissionsAsync()
        {
            try
            {
                var d = await _api.GetJson("/api/permissions");
                object reqs;
                if (d.TryGetValue("requests", out reqs) && reqs is ArrayList)
                {
                    foreach (var item in (ArrayList)reqs)
                    {
                        var pr = item as Dictionary<string, object>;
                        if (pr != null) ShowPermissionDialogIfNew(pr);
                    }
                }
            }
            catch { }
        }

        private void ShowPermissionDialogIfNew(Dictionary<string, object> pr)
        {
            string reqId = ApiClient.Str(pr, "request_id");
            if (string.IsNullOrEmpty(reqId) || _seenPermIds.Contains(reqId)) return;
            _seenPermIds.Add(reqId);

            string host = ApiClient.Str(pr, "hostname", ApiClient.Str(pr, "agent_id"));
            string agentId = ApiClient.Str(pr, "agent_id");
            string user = ApiClient.Str(pr, "username", "-");
            string action = ApiClient.Str(pr, "action", "uninstall").ToUpperInvariant();
            string reason = ApiClient.Str(pr, "reason", "Student requested protected action");

            bool approve = NativeUI.ShowConfirmDialog(
                this,
                "Master Permission Required",
                string.Format("Computer: {0} ({1})\nUser: {2}\nRequested Action: {3}\nReason: {4}\n\nApprove this request?", host, agentId, user, action, reason),
                "Approve Permission",
                false,
                "Deny Request"
            );
            Task.Run(async () =>
            {
                await _api.PostJson("/api/permission", new Dictionary<string, object>
                {
                    { "agent_id", agentId },
                    { "request_id", reqId },
                    { "approved", approve },
                    { "reason", approve ? "Approved by Master Console" : "Denied by Master Console" }
                });
            });
        }

        private void StartWsLoop()
        {
            Task.Run(async () =>
            {
                while (true)
                {
                    try
                    {
                        var ws = new ClientWebSocket();
                        await ws.ConnectAsync(_wsUri, CancellationToken.None);
                        _ws = ws;
                        var buf = new byte[1024 * 64];
                        using (var ms = new MemoryStream())
                        {
                            while (ws.State == WebSocketState.Open)
                            {
                                ms.SetLength(0);
                                WebSocketReceiveResult res;
                                do
                                {
                                    res = await ws.ReceiveAsync(new ArraySegment<byte>(buf), CancellationToken.None);
                                    if (res.MessageType == WebSocketMessageType.Close) break;
                                    ms.Write(buf, 0, res.Count);
                                } while (!res.EndOfMessage);
                                if (res.MessageType == WebSocketMessageType.Close) break;
                                string txt = Encoding.UTF8.GetString(ms.ToArray());
                                HandleWsBackground(txt);
                            }
                        }
                    }
                    catch { }
                    _ws = null;
                    await Task.Delay(2000);
                }
            });
        }

        private void HandleWsBackground(string raw)
        {
            try
            {
                var env = BackendManager.Json.Deserialize<Dictionary<string, object>>(raw);
                if (env == null) return;
                string typ = ApiClient.Str(env, "type");
                var payload = env.ContainsKey("payload") ? env["payload"] as Dictionary<string, object> : null;
                if (payload == null && typ != "relay_status") return;

                if (typ == "frame" && payload != null)
                {
                    string aid = ApiClient.Str(payload, "agent_id");
                    string b64 = ApiClient.Str(payload, "data_b64");
                    if (string.IsNullOrEmpty(b64)) return;
                    // Decode & Freeze JPEG on background thread with latest-frame coalescing so WPF never backlogs
                    var bmp = NativeUI.DecodeJpegBytes(Convert.FromBase64String(b64));
                    if (bmp == null) return;
                    lock (_frameCoalesceLock)
                    {
                        _pendingUiFrames[aid] = bmp;
                    }
                    if (Interlocked.CompareExchange(ref _frameFlushPending, 1, 0) == 0)
                    {
                        Dispatcher.BeginInvoke(new Action(FlushPendingFramesOnUi), System.Windows.Threading.DispatcherPriority.Render);
                    }
                    return;
                }

                Dispatcher.BeginInvoke(new Action(() => HandleWsUiEnvelope(typ, payload)));
            }
            catch { }
        }

        private void FlushPendingFramesOnUi()
        {
            Dictionary<string, BitmapImage> batch;
            lock (_frameCoalesceLock)
            {
                batch = new Dictionary<string, BitmapImage>(_pendingUiFrames);
                _pendingUiFrames.Clear();
                Interlocked.Exchange(ref _frameFlushPending, 0);
            }
            foreach (var kv in batch)
            {
                string aid = kv.Key;
                var bmp = kv.Value;
                Dictionary<string, object> ag;
                if (_agents.TryGetValue(aid, out ag) && ApiClient.Bool(ag, "monitoring_paused", false)) continue;
                _frames[aid] = bmp;
                UpdateCardImage(aid, bmp);
                if (_remoteWin != null && _remoteWin.AgentId == aid) _remoteWin.SetFrame(bmp);
            }
        }

        private void HandleWsUiEnvelope(string typ, Dictionary<string, object> payload)
        {
            try
            {
                if (typ == "agent_update" && payload != null)
                {
                    string id = ApiClient.Str(payload, "id");
                    if (!string.IsNullOrEmpty(id))
                    {
                        UpsertAgentDedup(id, payload);
                        if (ApiClient.Bool(payload, "monitoring_paused", false))
                        {
                            _frames.Remove(id);
                            if (_remoteWin != null && _remoteWin.AgentId == id) _remoteWin.SetFrame(null);
                        }
                        RenderGrid();
                    }
                }
                else if (typ == "agent_removed" && payload != null)
                {
                    string id = ApiClient.Str(payload, "id");
                    if (!string.IsNullOrEmpty(id))
                    {
                        _agents.Remove(id);
                        _frames.Remove(id);
                        _selected.Remove(id);
                        RenderGrid();
                    }
                }
                else if (typ == "screenshot" && payload != null)
                {
                    string aid = ApiClient.Str(payload, "agent_id");
                    string b64 = ApiClient.Str(payload, "data_b64");
                    if (!string.IsNullOrEmpty(b64))
                    {
                        var sfd = new System.Windows.Forms.SaveFileDialog { FileName = "amuran-screenshot-" + aid + ".jpg", Filter = "JPEG Image (*.jpg)|*.jpg" };
                        if (sfd.ShowDialog() == System.Windows.Forms.DialogResult.OK)
                        {
                            File.WriteAllBytes(sfd.FileName, Convert.FromBase64String(b64));
                            ShowToast("Screenshot saved to " + sfd.FileName);
                        }
                    }
                }
                else if (typ == "collected_file" && payload != null)
                {
                    string fname = ApiClient.Str(payload, "filename", "collected.bin");
                    string b64 = ApiClient.Str(payload, "data_b64");
                    if (!string.IsNullOrEmpty(b64))
                    {
                        var sfd = new System.Windows.Forms.SaveFileDialog { FileName = fname, Filter = "All Files (*.*)|*.*" };
                        if (sfd.ShowDialog() == System.Windows.Forms.DialogResult.OK)
                        {
                            File.WriteAllBytes(sfd.FileName, Convert.FromBase64String(b64));
                            ShowToast("Saved collected file: " + sfd.FileName);
                        }
                    }
                }
                else if (typ == "auth_result" && payload != null)
                {
                    string aid = ApiClient.Str(payload, "agent_id");
                    ShowToast(ApiClient.Bool(payload, "ok", false)
                        ? string.Format("E2EE active on {0} ({1})", aid, ApiClient.Str(payload, "role"))
                        : string.Format("Auth rejected on {0}: {1}", aid, ApiClient.Str(payload, "message")));
                }
                else if (typ == "relay_status")
                {
                    var _t = RefreshStatusAsync();
                }
                else if (typ == "permission_request" && payload != null)
                {
                    ShowPermissionDialogIfNew(payload);
                }
            }
            catch { }
        }

        private void UpdateCardImage(string agentId, BitmapImage bmp)
        {
            Border card;
            if (!_cardMap.TryGetValue(agentId, out card)) return;
            var outer = card.Child as StackPanel;
            if (outer == null || outer.Children.Count < 1) return;
            var screenBox = outer.Children[0] as Grid;
            if (screenBox == null) return;
            foreach (var child in screenBox.Children)
            {
                var im = child as Image;
                if (im != null) { im.Source = bmp; im.Visibility = Visibility.Visible; }
                var tb = child as TextBlock;
                if (tb != null && tb.Name == "waitLbl") tb.Visibility = Visibility.Collapsed;
            }
        }

        private void RenderGrid()
        {
            var all = _agents.Values.ToList();
            _emptyMonitorBox.Visibility = all.Count == 0 ? Visibility.Visible : Visibility.Collapsed;

            int onlineCount = all.Count(a => ApiClient.Bool(a, "online", false));
            _selSummaryText.Text = string.Format("{0} selected · {1} online", _selected.Count, onlineCount);

            // Rebuild location pills
            var locs = new List<string> { "ALL" };
            foreach (var a in all)
            {
                string l = ApiClient.Str(a, "location", "Classroom");
                if (!locs.Contains(l)) locs.Add(l);
            }
            _locationPills.Children.Clear();
            foreach (var loc in locs)
            {
                string l = loc;
                var b = new Button
                {
                    Content = l == "ALL" ? string.Format("All ({0})", all.Count) : l,
                    Cursor = Cursors.Hand,
                    Margin = new Thickness(0, 0, 6, 0),
                    Padding = new Thickness(10, 4, 10, 4),
                    FontSize = 11,
                    FontWeight = FontWeights.SemiBold,
                    Background = _locationFilter == l ? Theme.AccentDim : Theme.Panel,
                    Foreground = _locationFilter == l ? Theme.BrushFrom("#34D399") : Theme.Muted,
                    BorderBrush = _locationFilter == l ? Theme.Accent : Theme.Border,
                    BorderThickness = new Thickness(1)
                };
                b.Click += (s, e) => { _locationFilter = l; RenderGrid(); };
                _locationPills.Children.Add(b);
            }

            string q = (_searchBox.Text ?? "").Trim().ToLowerInvariant();
            _computerGrid.Children.Clear();
            _cardMap.Clear();

            foreach (var a in all)
            {
                string id = ApiClient.Str(a, "id");
                string loc = ApiClient.Str(a, "location", "Classroom");
                if (_locationFilter != "ALL" && loc != _locationFilter) continue;

                string host = ApiClient.Str(a, "hostname", id);
                string user = ApiClient.Str(a, "username", "user");
                string localIp = ApiClient.Str(a, "local_ip");
                string tsIp = ApiClient.Str(a, "tailscale_ip");
                if (!string.IsNullOrEmpty(q))
                {
                    string hay = (host + " " + user + " " + localIp + " " + tsIp + " " + loc + " " + id).ToLowerInvariant();
                    if (!hay.Contains(q)) continue;
                }

                bool isSel = _selected.Contains(id);
                bool online = ApiClient.Bool(a, "online", false);
                bool paused = ApiClient.Bool(a, "monitoring_paused", false);
                bool allowCtrl = ApiClient.Bool(a, "allow_remote_control", true) && !ApiClient.Bool(a, "read_only", false);
                string appVer = ApiClient.Str(a, "app_version", "");
                bool legacyOld = IsVersionBelow21(appVer);
                string netMode = ApiClient.Str(a, "network_mode", "auto") == "lan_only" ? "LAN ONLY" : "ANY NET";
                string connMode = ApiClient.Str(a, "connection_mode", "lan").ToUpperInvariant();
                string roleTag = ApiClient.Str(a, "install_role") == "both" ? " · BOTH" : "";
                int mastersCount = (a.ContainsKey("active_masters") && a["active_masters"] is ArrayList) ? ((ArrayList)a["active_masters"]).Count : 0;

                var card = new Border
                {
                    Width = _cardWidth,
                    Margin = new Thickness(0, 0, 14, 14),
                    Background = Theme.Panel,
                    BorderBrush = isSel ? Theme.Accent : Theme.Border,
                    BorderThickness = new Thickness(isSel ? 2 : 1),
                    CornerRadius = new CornerRadius(10),
                    ClipToBounds = true,
                    Cursor = Cursors.Hand
                };
                var outer = new StackPanel();

                var screenBox = new Grid { Height = Math.Round(_cardWidth * 9.0 / 16.0), Background = Theme.BrushFrom("#020403") };
                BitmapImage bmp;
                _frames.TryGetValue(id, out bmp);
                var img = new Image { Stretch = Stretch.Uniform, Source = bmp, Visibility = (!paused && bmp != null) ? Visibility.Visible : Visibility.Collapsed };
                screenBox.Children.Add(img);

                var waitLbl = new TextBlock
                {
                    Name = "waitLbl",
                    Text = paused ? "Privacy Paused (Both Mode)" : "Awaiting encrypted stream...",
                    Foreground = paused ? Theme.WarnText : Theme.BrushFrom("#4B6356"),
                    FontSize = 12,
                    HorizontalAlignment = HorizontalAlignment.Center,
                    VerticalAlignment = VerticalAlignment.Center,
                    Visibility = (!paused && bmp != null) ? Visibility.Collapsed : Visibility.Visible
                };
                screenBox.Children.Add(waitLbl);

                var locPill = new Border { Background = Theme.BrushFrom("#D9050807"), BorderBrush = Theme.Border, BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(5), Padding = new Thickness(7, 2, 7, 2), HorizontalAlignment = HorizontalAlignment.Left, VerticalAlignment = VerticalAlignment.Top, Margin = new Thickness(8) };
                locPill.Child = new TextBlock { Text = loc + roleTag, Foreground = Theme.Muted, FontSize = 10, FontWeight = FontWeights.SemiBold };
                screenBox.Children.Add(locPill);

                string e2eeText = (legacyOld ? "UPDATE ADVISED (<v2.1) · " : "") + "AES-256-GCM" + (mastersCount > 1 ? " · " + mastersCount + " Masters" : "") + (!allowCtrl ? " · View-Only" : "");
                var e2eePill = new Border { Background = Theme.BrushFrom("#D9050807"), BorderBrush = Theme.BrushFrom(legacyOld ? "#F59E0B" : "#7010B981"), BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(5), Padding = new Thickness(7, 2, 7, 2), HorizontalAlignment = HorizontalAlignment.Right, VerticalAlignment = VerticalAlignment.Top, Margin = new Thickness(8) };
                e2eePill.Child = new TextBlock { Text = e2eeText, Foreground = Theme.BrushFrom(legacyOld ? "#FBBF24" : "#34D399"), FontSize = 10, FontWeight = FontWeights.Bold };
                screenBox.Children.Add(e2eePill);

                var chk = new Border
                {
                    Width = 20,
                    Height = 20,
                    CornerRadius = new CornerRadius(6),
                    Background = isSel ? Theme.Accent : Theme.BrushFrom("#D9050807"),
                    BorderBrush = isSel ? Theme.Accent : Theme.BorderHi,
                    BorderThickness = new Thickness(1.5),
                    HorizontalAlignment = HorizontalAlignment.Right,
                    VerticalAlignment = VerticalAlignment.Bottom,
                    Margin = new Thickness(8)
                };
                if (isSel) chk.Child = Icons.Path(Icons.Check, Theme.AccentDarkText, 12);
                screenBox.Children.Add(chk);
                outer.Children.Add(screenBox);

                var meta = new DockPanel { Margin = new Thickness(10, 9, 10, 10) };
                var rightMeta = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
                TextBlock modeTxt;
                rightMeta.Children.Add(NativeUI.MakeBadge("", connMode + " · " + netMode, "neutral", out modeTxt));
                var ctrlBtn = NativeUI.MakeButton(allowCtrl ? Icons.Cursor : Icons.Eye, allowCtrl ? "Control" : "View", "primary", (s, e) =>
                {
                    e.Handled = true;
                    _selected.Clear();
                    _selected.Add(id);
                    RenderGrid();
                    OpenRemote(allowCtrl);
                });
                ctrlBtn.Padding = new Thickness(8, 4, 8, 4);
                ctrlBtn.Margin = new Thickness(0);
                rightMeta.Children.Add(ctrlBtn);
                DockPanel.SetDock(rightMeta, Dock.Right);
                meta.Children.Add(rightMeta);

                var leftMeta = new StackPanel { VerticalAlignment = VerticalAlignment.Center };
                var titleRow = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
                titleRow.Children.Add(new Ellipse { Width = 8, Height = 8, Fill = online ? Theme.AccentHi : Theme.Danger, Margin = new Thickness(0, 0, 6, 0) });
                titleRow.Children.Add(new TextBlock { Text = host, FontWeight = FontWeights.Bold, FontSize = 13, Foreground = Theme.Text });
                leftMeta.Children.Add(titleRow);
                leftMeta.Children.Add(new TextBlock
                {
                    Text = user + " · " + localIp + (string.IsNullOrEmpty(tsIp) ? "" : (" · TS:" + tsIp)),
                    Foreground = Theme.Muted,
                    FontSize = 11,
                    Margin = new Thickness(0, 2, 0, 0)
                });
                meta.Children.Add(leftMeta);
                outer.Children.Add(meta);

                card.Child = outer;
                card.MouseLeftButtonUp += (s, e) =>
                {
                    if (e.ClickCount >= 2)
                    {
                        _selected.Clear();
                        _selected.Add(id);
                        RenderGrid();
                        OpenRemote(allowCtrl);
                        return;
                    }
                    if (_selected.Contains(id)) _selected.Remove(id);
                    else _selected.Add(id);
                    RenderGrid();
                };
                _cardMap[id] = card;
                _computerGrid.Children.Add(card);
            }
        }

        private void SelectAll()
        {
            foreach (var k in _agents.Keys) _selected.Add(k);
            RenderGrid();
        }

        private void ClearSelection()
        {
            _selected.Clear();
            RenderGrid();
        }

        private async void SendFeature(string uid, string action, Dictionary<string, object> args = null)
        {
            if (_selected.Count == 0) { ShowToast("Select at least one computer first"); return; }
            await _api.PostJson("/api/feature", new Dictionary<string, object>
            {
                { "agent_ids", _selected.ToArray() },
                { "feature_uid", uid },
                { "action", action },
                { "arguments", args ?? new Dictionary<string, object>() }
            });
            ShowToast(string.Format("Command sent ({0}) to {1} PC(s)", action, _selected.Count));
        }

        private void PromptMessage()
        {
            if (_selected.Count == 0) { ShowToast("Select at least one computer first"); return; }
            string msg = NativeUI.ShowPromptDialog(this, "Send Message", "Enter message to display on selected student PC(s):");
            if (!string.IsNullOrEmpty(msg)) SendFeature("e75ae9c8-ac17-4d00-8f0d-019348346208", "start", new Dictionary<string, object> { { "message", msg } });
        }

        private void PromptStartApp()
        {
            if (_selected.Count == 0) { ShowToast("Select at least one computer first"); return; }
            string cmd = NativeUI.ShowPromptDialog(this, "Start Application", "Enter application or command to launch (e.g. notepad.exe):");
            if (!string.IsNullOrEmpty(cmd)) SendFeature("da9ca56a-b2ad-4fff-8f8a-929b2927b442", "start", new Dictionary<string, object> { { "command", cmd } });
        }

        private void PromptOpenUrl()
        {
            if (_selected.Count == 0) { ShowToast("Select at least one computer first"); return; }
            string url = NativeUI.ShowPromptDialog(this, "Open Website on Student PC", "Enter URL (https://...):");
            if (!string.IsNullOrEmpty(url)) SendFeature("8a11a75d-b3db-48b6-b9cb-f8422ddd5b0c", "start", new Dictionary<string, object> { { "url", url } });
        }

        private void PromptCollectFile()
        {
            if (_selected.Count == 0) { ShowToast("Select at least one computer first"); return; }
            string fn = NativeUI.ShowPromptDialog(this, "Collect File", "Filename inside Desktop\\AMURAN_Files (leave blank for first file):", "", true);
            if (fn != null) SendFeature("5a14c971-e93c-457f-97a0-0b8f1058a58e", "start", new Dictionary<string, object> { { "filename", fn } });
        }

        private void SendFile()
        {
            if (_selected.Count == 0) { ShowToast("Select at least one computer first"); return; }
            var ofd = new System.Windows.Forms.OpenFileDialog { Title = "Select File to Distribute to Student PC(s)" };
            if (ofd.ShowDialog() == System.Windows.Forms.DialogResult.OK)
            {
                byte[] data = File.ReadAllBytes(ofd.FileName);
                string b64 = Convert.ToBase64String(data);
                SendFeature("4a70bd5a-fab2-4a4b-a92a-a1e81d2b75ed", "start", new Dictionary<string, object>
                {
                    { "filename", System.IO.Path.GetFileName(ofd.FileName) },
                    { "data_b64", b64 }
                });
            }
        }

        private void StopAgentAction()
        {
            if (_selected.Count == 0) { ShowToast("Select at least one computer first"); return; }
            bool ok = NativeUI.ShowConfirmDialog(
                this,
                "Stop Student Agent",
                string.Format("Authorize stopping background Student Agent and removing Windows Startup on {0} selected PC(s)?", _selected.Count),
                "Stop Agent",
                true
            );
            if (ok) SendFeature("c8e12a90-4a11-4f5c-b9e2-119988776601", "start");
        }

        private async void ToggleDemo()
        {
            if (_selected.Count == 0 && !_demoActive) { ShowToast("Select student PCs to broadcast your screen to"); return; }
            _demoActive = !_demoActive;
            var ids = _selected.Count > 0 ? _selected.ToArray() : _agents.Keys.ToArray();
            await _api.PostJson("/api/feature", new Dictionary<string, object>
            {
                { "agent_ids", ids },
                { "feature_uid", "6f4cd922-b63e-40bf-9451-536065c7cdf9" },
                { "action", _demoActive ? "start" : "stop" }
            });
            NativeUI.SetButtonContent(_demoBtn, _demoActive ? Icons.StopBox : Icons.Play, _demoActive ? "Stop Demo" : "Start Demo", _demoActive ? Theme.DangerText : Theme.Text);
            _demoBtn.Background = _demoActive ? Theme.DangerBg : Theme.Panel2;
            _demoBtn.BorderBrush = _demoActive ? Theme.DangerBorder : Theme.Border;
            ShowToast(_demoActive ? "Broadcasting live screen Demo..." : "Stopped Demo");
        }

        private async Task ScanLanAsync()
        {
            ShowToast("Scanning LAN (UDP :12101)...");
            try
            {
                var res = await _api.PostJson("/api/computers/scan", new Dictionary<string, object>());
                int n = (res.ContainsKey("discovered") && res["discovered"] is ArrayList) ? ((ArrayList)res["discovered"]).Count : 0;
                ShowToast(n > 0 ? string.Format("Discovered {0} LAN PC(s)!", n) : "No LAN Student Agents responded on UDP :12101");
            }
            catch { ShowToast("LAN scan failed"); }
        }

        private async void OpenRemote(bool control)
        {
            string id = _selected.FirstOrDefault();
            if (string.IsNullOrEmpty(id))
            {
                if (_agents.Count == 1)
                {
                    id = _agents.Keys.First();
                    _selected.Add(id);
                    RenderGrid();
                }
                else
                {
                    ShowToast("Select a computer first");
                    return;
                }
            }
            Dictionary<string, object> a;
            _agents.TryGetValue(id, out a);
            string host = ApiClient.Str(a, "hostname", id);
            string hostIp = ApiClient.Str(a, "local_ip");
            if (string.IsNullOrEmpty(hostIp)) hostIp = ApiClient.Str(a, "tailscale_ip");
            BitmapImage bmp;
            _frames.TryGetValue(id, out bmp);

            bool sameTarget = _remoteWin != null && (_remoteWin.AgentId == id || (IsNonLoopbackIp(hostIp) && hostIp == _remoteWin.HostIp));
            if (sameTarget)
            {
                _remoteWin.ReuseForSession(id, host, hostIp, control, bmp);
            }
            else
            {
                if (_remoteWin != null) { try { _remoteWin.Close(); } catch { } }
                _remoteWin = new RemoteControlWindow(id, host, hostIp, control, _api, bmp, SendRemoteInputWs, async () =>
                {
                    var curId = _remoteWin != null ? _remoteWin.AgentId : id;
                    _remoteWin = null;
                    try
                    {
                        await _api.PostJson("/api/feature", new Dictionary<string, object>
                        {
                            { "agent_ids", new object[] { curId } },
                            { "feature_uid", "a18e545b-1321-4d4e-ac34-adc421c6e9c8" },
                            { "action", "stop" }
                        });
                    }
                    catch { }
                });
                _remoteWin.Icon = this.Icon;
                _remoteWin.Show();
            }

            await _api.PostJson("/api/feature", new Dictionary<string, object>
            {
                { "agent_ids", new object[] { id } },
                { "feature_uid", control ? "ca00ad68-1709-4abe-85e2-48dff6ccf8a2" : "a18e545b-1321-4d4e-ac34-adc421c6e9c8" },
                { "action", "start" }
            });
        }

        private async Task SendRemoteInputWs(string agentId, object payload)
        {
            var ws = _ws;
            if (ws == null || ws.State != WebSocketState.Open) return;
            try
            {
                string msg = BackendManager.Json.Serialize(new Dictionary<string, object>
                {
                    { "type", "input" },
                    { "to", agentId },
                    { "payload", payload }
                });
                byte[] b = Encoding.UTF8.GetBytes(msg);
                await ws.SendAsync(new ArraySegment<byte>(b), WebSocketMessageType.Text, true, CancellationToken.None);
            }
            catch { }
        }
    }

    public class StudentWindow : Window
    {
        private readonly ApiClient _agentApi;
        private readonly TextBlock _pcText;
        private readonly Border _statusPill;
        private readonly TextBlock _statusPillText;
        private readonly TextBlock _filePathLabel;
        private readonly PasswordBox _pwBox;
        private readonly TextBox _pwPlainBox;
        private readonly TextBlock _msgText;
        private readonly Border _tsBox;
        private readonly TextBlock _tsMsgText;
        private readonly StackPanel _tsLinkHost;
        private bool _showPw;
        private string _selectedFilePath = "";
        private System.Windows.Forms.NotifyIcon _trayIcon;

        public StudentWindow(string baseDir, int agentPort)
        {
            _agentApi = new ApiClient("http://127.0.0.1:" + agentPort);

            Title = "AMURAN Monitor — Student PC";
            Width = 560;
            Height = 520;
            WindowStartupLocation = WindowStartupLocation.CenterScreen;
            ResizeMode = ResizeMode.NoResize;
            AllowDrop = true;
            Background = Theme.Bg;
            Foreground = Theme.Text;
            NativeUI.ApplyDarkTitleBar(this);
            NativeUI.ApplyWindowIcon(this, System.IO.Path.Combine(baseDir, "ui", "assets", "amuran.ico"));

            var card = new Border { Margin = new Thickness(20), Background = Theme.Panel, BorderBrush = Theme.Border, BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(12), Padding = new Thickness(22) };
            var stack = new StackPanel();

            var hdr = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 0, 0, 12) };
            var bmp = NativeUI.LoadPng(System.IO.Path.Combine(baseDir, "ui", "assets", "amuran-logo.png"));
            if (bmp != null) hdr.Children.Add(new Image { Source = bmp, Width = 38, Height = 38, Margin = new Thickness(0, 0, 12, 0) });
            var hText = new StackPanel { VerticalAlignment = VerticalAlignment.Center };
            hText.Children.Add(new TextBlock { Text = "AMURAN Monitor — Student PC", FontSize = 16.5, FontWeight = FontWeights.Bold });
            hText.Children.Add(new TextBlock { Text = "Protected Classroom Endpoint · RSA-4096 + E2EE · Developer: BK", Foreground = Theme.Muted, FontSize = 11.5 });
            hdr.Children.Add(hText);
            stack.Children.Add(hdr);

            var statBox = new Border { Background = Theme.Panel2, BorderBrush = Theme.Border, BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(8), Padding = new Thickness(12), Margin = new Thickness(0, 0, 0, 14) };
            var statDock = new DockPanel();
            _statusPill = NativeUI.MakeBadge(Icons.Shield, "Checking...", "neutral", out _statusPillText);
            DockPanel.SetDock(_statusPill, Dock.Right);
            statDock.Children.Add(_statusPill);
            _pcText = new TextBlock { Text = "PC: Connecting to agent...", Foreground = Theme.Text, FontSize = 13, VerticalAlignment = VerticalAlignment.Center };
            statDock.Children.Add(_pcText);
            statBox.Child = statDock;
            stack.Children.Add(statBox);

            var subHdr = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 0, 0, 4) };
            var kic = (FrameworkElement)Icons.Path(Icons.Key, Theme.Accent, 15);
            kic.Margin = new Thickness(0, 0, 7, 0);
            subHdr.Children.Add(kic);
            subHdr.Children.Add(new TextBlock { Text = "Import Master Key File (.amuranauth / .veyonauth)", FontWeight = FontWeights.Bold, FontSize = 13.5 });
            stack.Children.Add(subHdr);
            stack.Children.Add(new TextBlock { Text = "Select the .amuranauth / .veyonauth file from your Master PC or Android app (leave password blank if none was set).", Foreground = Theme.Muted, FontSize = 12, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 0, 0, 10) });

            var fileRow = new DockPanel { Margin = new Thickness(0, 0, 0, 10) };
            var pickBtn = NativeUI.MakeButton(Icons.Folder, "Browse Key File...", "normal", (s, e) => BrowseFile());
            pickBtn.Margin = new Thickness(0, 0, 10, 0);
            DockPanel.SetDock(pickBtn, Dock.Left);
            fileRow.Children.Add(pickBtn);
            _filePathLabel = new TextBlock { Text = "No file selected (or drag & drop here)", Foreground = Theme.Muted, FontSize = 12, VerticalAlignment = VerticalAlignment.Center, TextTrimming = TextTrimming.CharacterEllipsis };
            fileRow.Children.Add(_filePathLabel);
            stack.Children.Add(fileRow);

            var pwRow = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 0, 0, 8) };
            _pwBox = new PasswordBox { Width = 240, Padding = new Thickness(9, 6, 9, 6), Background = Theme.InputBg, Foreground = Theme.Text, BorderBrush = Theme.Border, Margin = new Thickness(0, 0, 6, 0) };
            _pwPlainBox = NativeUI.MakeTextBox("", 240);
            _pwPlainBox.Visibility = Visibility.Collapsed;
            _pwPlainBox.Margin = new Thickness(0, 0, 6, 0);
            pwRow.Children.Add(_pwBox);
            pwRow.Children.Add(_pwPlainBox);
            var eyeBtn = NativeUI.MakeButton(Icons.Eye, "", "normal", (s, e) =>
            {
                _showPw = !_showPw;
                if (_showPw) { _pwPlainBox.Text = _pwBox.Password; _pwBox.Visibility = Visibility.Collapsed; _pwPlainBox.Visibility = Visibility.Visible; }
                else { _pwBox.Password = _pwPlainBox.Text; _pwPlainBox.Visibility = Visibility.Collapsed; _pwBox.Visibility = Visibility.Visible; }
            }, "Show / Hide Password");
            pwRow.Children.Add(eyeBtn);
            pwRow.Children.Add(NativeUI.MakeButton(Icons.Check, "Import & Connect", "primary", async (s, e) => await ImportSelectedAsync()));
            stack.Children.Add(pwRow);

            _msgText = new TextBlock { FontSize = 12.5, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 4, 0, 4), Foreground = Theme.Accent };
            stack.Children.Add(_msgText);

            _tsBox = new Border { Background = Theme.AccentDim, BorderBrush = Theme.Accent, BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(8), Padding = new Thickness(12), Margin = new Thickness(0, 8, 0, 0), Visibility = Visibility.Collapsed };
            var tsStack = new StackPanel();
            tsStack.Children.Add(new TextBlock { Text = "Cross-ISP Setup Permission (Tailscale)", FontWeight = FontWeights.Bold, FontSize = 13, Foreground = Theme.Text });
            tsStack.Children.Add(new TextBlock { Text = "Your teacher configured Tailscale for cross-network monitoring. Download and connect Tailscale on this Student PC?", Foreground = Theme.Muted, FontSize = 12, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 4, 0, 8) });
            tsStack.Children.Add(NativeUI.MakeButton(Icons.Mesh, "Allow & Setup Tailscale", "primary", async (s, e) => await SetupTailscaleAsync()));
            _tsMsgText = new TextBlock { FontSize = 12, Foreground = Theme.Text, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 6, 0, 0) };
            tsStack.Children.Add(_tsMsgText);
            _tsLinkHost = new StackPanel { Margin = new Thickness(0, 4, 0, 0) };
            tsStack.Children.Add(_tsLinkHost);
            _tsBox.Child = tsStack;
            stack.Children.Add(_tsBox);

            card.Child = stack;
            Content = card;

            DragOver += (s, e) => { e.Effects = e.Data.GetDataPresent(DataFormats.FileDrop) ? DragDropEffects.Copy : DragDropEffects.None; e.Handled = true; };
            Drop += (s, e) =>
            {
                var files = e.Data.GetData(DataFormats.FileDrop) as string[];
                if (files != null && files.Length > 0)
                {
                    _selectedFilePath = files[0];
                    _filePathLabel.Text = _selectedFilePath;
                    _filePathLabel.Foreground = Theme.Text;
                }
            };

            var timer = new DispatcherTimer { Interval = TimeSpan.FromSeconds(3.5) };
            timer.Tick += async (s, e) => await PollHealthAsync();
            timer.Start();
            Loaded += async (s, e) => await PollHealthAsync();

            try
            {
                string icoPath = System.IO.Path.Combine(baseDir, "ui", "assets", "amuran.ico");
                System.Drawing.Icon trayIco = File.Exists(icoPath)
                    ? new System.Drawing.Icon(icoPath)
                    : System.Drawing.SystemIcons.Application;
                var menu = new System.Windows.Forms.ContextMenuStrip();
                menu.Items.Add("Open AMURAN Student", null, (s, e) => Dispatcher.BeginInvoke(new Action(() =>
                {
                    Show();
                    ShowInTaskbar = true;
                    WindowState = WindowState.Normal;
                    Activate();
                })));
                menu.Items.Add("Hide to Tray", null, (s, e) => Dispatcher.BeginInvoke(new Action(() => { WindowState = WindowState.Minimized; })));
                _trayIcon = new System.Windows.Forms.NotifyIcon
                {
                    Icon = trayIco,
                    Text = "AMURAN Monitor — Student PC",
                    Visible = true,
                    ContextMenuStrip = menu
                };
                _trayIcon.DoubleClick += (s, e) => Dispatcher.BeginInvoke(new Action(() =>
                {
                    Show();
                    ShowInTaskbar = true;
                    WindowState = WindowState.Normal;
                    Activate();
                }));
            }
            catch { }
            StateChanged += (s, e) =>
            {
                if (WindowState == WindowState.Minimized && _trayIcon != null)
                {
                    ShowInTaskbar = false;
                    Hide();
                }
            };
            Closed += (s, e) =>
            {
                if (_trayIcon != null)
                {
                    _trayIcon.Visible = false;
                    _trayIcon.Dispose();
                    _trayIcon = null;
                }
            };
        }

        private void BrowseFile()
        {
            var ofd = new System.Windows.Forms.OpenFileDialog
            {
                Title = "Select Master Onboarding Key File",
                Filter = "AMURAN & Veyon Auth (*.amuranauth;*.veyonauth)|*.amuranauth;*.veyonauth|All Files (*.*)|*.*"
            };
            if (ofd.ShowDialog() == System.Windows.Forms.DialogResult.OK)
            {
                _selectedFilePath = ofd.FileName;
                _filePathLabel.Text = _selectedFilePath;
                _filePathLabel.Foreground = Theme.Text;
            }
        }

        private async Task PollHealthAsync()
        {
            try
            {
                var d = await _agentApi.GetJson("/health");
                string host = ApiClient.Str(d, "hostname", "Student PC");
                string kname = ApiClient.Str(d, "key_name");
                _pcText.Text = "PC: " + host + (string.IsNullOrEmpty(kname) ? "" : (" · Key: " + kname));

                int authCount = ApiClient.Int(d, "authorized_count", 0);
                int activeMasters = (d.ContainsKey("active_masters") && d["active_masters"] is ArrayList) ? ((ArrayList)d["active_masters"]).Count : 0;
                if (authCount > 0)
                {
                    NativeUI.UpdateBadge(_statusPill, activeMasters > 0 ? "Monitored by Master" : "Key Installed · Auto-Connecting", "ok");
                }
                else
                {
                    NativeUI.UpdateBadge(_statusPill, "Awaiting Master Key", "warn");
                }
            }
            catch { }
        }

        private async Task ImportSelectedAsync()
        {
            if (string.IsNullOrEmpty(_selectedFilePath) || !File.Exists(_selectedFilePath))
            {
                BrowseFile();
                if (string.IsNullOrEmpty(_selectedFilePath) || !File.Exists(_selectedFilePath)) return;
            }
            string pw = _showPw ? _pwPlainBox.Text : _pwBox.Password;
            string docTxt = File.ReadAllText(_selectedFilePath);
            var res = await _agentApi.PostJson("/import", new Dictionary<string, object> { { "doc", docTxt }, { "password", pw } });
            bool ok = ApiClient.Bool(res, "ok", false);
            _msgText.Foreground = ok ? Theme.BrushFrom("#34D399") : Theme.DangerText;
            _msgText.Text = ok ? "Connected! Automatic startup is active." : ("Error: " + ApiClient.Str(res, "error", "Import failed"));
            if (ok && ApiClient.Bool(res, "needs_tailscale_permission", false))
            {
                _tsBox.Visibility = Visibility.Visible;
            }
            await PollHealthAsync();
        }

        private async Task SetupTailscaleAsync()
        {
            _tsMsgText.Text = "Installing / connecting Tailscale (permission granted)...";
            _tsLinkHost.Children.Clear();
            var d = await _agentApi.PostJson("/setup-tailscale", new Dictionary<string, object> { { "confirm_permission", true } });
            if (ApiClient.Bool(d, "ok", false))
            {
                string loginUrl = ApiClient.Str(d, "login_url");
                string ip = ApiClient.Str(d, "ip");
                if (!string.IsNullOrEmpty(loginUrl) && string.IsNullOrEmpty(ip))
                {
                    _tsMsgText.Text = "Sign in once in your default browser to authorize this PC:";
                    _tsLinkHost.Children.Add(NativeUI.MakeButton(Icons.External, "Open Tailscale Login", "normal", (s, e) => NativeUI.OpenExternalUrl(loginUrl)));
                }
                else
                {
                    _tsMsgText.Text = "Tailscale connected (" + (string.IsNullOrEmpty(ip) ? "ready" : ip) + "). Relay linking automatically!";
                }
            }
            else
            {
                _tsMsgText.Foreground = Theme.DangerText;
                _tsMsgText.Text = "Setup error: " + ApiClient.Str(d, "error", "failed");
            }
            await PollHealthAsync();
        }
    }

    public static class Program
    {
        [STAThread]
        public static void Main(string[] args)
        {
            string baseDir = BackendManager.ResolveInstallBaseDir();
            string role = BackendManager.ReadInstallRole(baseDir);

            bool forceStudent = args.Any(a => a == "--student");
            bool forceMaster = args.Any(a => a == "--master");
            int exitAfterMs = 0;
            for (int i = 0; i < args.Length - 1; i++)
            {
                if (args[i] == "--smoke-ms") int.TryParse(args[i + 1], out exitAfterMs);
            }

            var app = new Application();
            Window win;
            if (forceStudent || (!forceMaster && role == "student"))
            {
                int agentPort = BackendManager.EnsureAgentRunning(baseDir);
                win = new StudentWindow(baseDir, agentPort);
            }
            else
            {
                int masterPort = BackendManager.EnsureMasterRunning(baseDir);
                win = new MasterConsoleWindow(baseDir, role, masterPort);
            }

            if (exitAfterMs > 0)
            {
                var t = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(exitAfterMs) };
                t.Tick += (s, e) => { t.Stop(); win.Close(); app.Shutdown(0); };
                t.Start();
            }
            app.Run(win);
        }
    }
}
