using System;
using System.Collections;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Documents;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Threading;

namespace AmuranDesktop
{
    public class ConfiguratorWindow : Window
    {
        private readonly string _baseDir;
        private readonly string _role;
        private readonly ApiClient _api;

        private string _roomId = "";
        private string _installRole = "master";
        private readonly Dictionary<string, Button> _navButtons = new Dictionary<string, Button>();
        private readonly Dictionary<string, FrameworkElement> _sections = new Dictionary<string, FrameworkElement>();

        private readonly TextBlock _roleBadgeText;
        private readonly TextBlock _keyBadgeText;
        private readonly Border _relayBadge;
        private readonly TextBlock _relayBadgeText;
        private readonly Button _bothNavBtn;
        private readonly Border _toastBox;
        private readonly TextBlock _toastText;

        // General & Defaults
        private TextBox _defMasterId, _defAgentPort, _defLocation;
        private ComboBox _defNetMode;

        // Keys
        private TextBox _newKeyName, _importKeyName, _importPemText;
        private StackPanel _keysListHost;

        // Onboarding
        private TextBox _docKeyName, _docRelayUrl, _docLocation, _docCoMasterName, _docCoMasterPem, _docPreview;
        private PasswordBox _docImportPwBox;
        private TextBox _docImportPwPlain;
        private bool _showDocPw;
        private ComboBox _docFormat, _docTransport, _docNetworkMode;

        // Network & Cross-ISP
        private Border _tsStatusBadge, _cfStatusBadge;
        private TextBlock _tsStatusText, _cfStatusText;
        private StackPanel _tsLoginHost;
        private TextBox _relayUrlInput, _roomIdInput, _roomSecretInput;
        private TextBox _compName, _compHost, _compPort, _compMac;
        private StackPanel _dirListHost;

        // Security
        private StackPanel _auditListHost;

        // Both Mode
        private TextBlock _bothStatusText;
        private Button _bothStartBtn;
        private CheckBox _bothCont, _bothPause, _bothRemote;
        private PasswordBox _bothDocPw;
        private TextBox _bothDocPwPlain;
        private bool _showBothPw;
        private string _bothDocPath = "";
        private TextBlock _bothDocPathLbl;

        public ConfiguratorWindow(string baseDir, string role, int masterPort)
        {
            _baseDir = baseDir;
            _role = role;
            _api = new ApiClient("http://127.0.0.1:" + masterPort);

            Title = "AMURAN Configurator — System & Key Setup";
            Width = 1180;
            Height = 800;
            MinWidth = 920;
            MinHeight = 600;
            WindowStartupLocation = WindowStartupLocation.CenterScreen;
            Background = Theme.Bg;
            Foreground = Theme.Text;
            NativeUI.ApplyDarkTitleBar(this);
            NativeUI.ApplyWindowIcon(this, Path.Combine(baseDir, "ui", "assets", "amuran-configurator.ico"));

            var shell = new DockPanel();

            // HEADER
            var header = new Border { Background = Theme.Panel, BorderBrush = Theme.Border, BorderThickness = new Thickness(0, 0, 0, 1), Padding = new Thickness(18, 10, 18, 10) };
            var hdrDock = new DockPanel();
            var right = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            right.Children.Add(NativeUI.MakeButton(Icons.Monitor, "Open Monitoring Console", "primary", (s, e) => OpenMonitorApp()));
            DockPanel.SetDock(right, Dock.Right);
            hdrDock.Children.Add(right);

            var brandLeft = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            var cfgBmp = NativeUI.LoadPng(Path.Combine(baseDir, "ui", "assets", "amuran-configurator.png")) ??
                         NativeUI.LoadPng(Path.Combine(baseDir, "ui", "assets", "amuran-logo.png"));
            if (cfgBmp != null) brandLeft.Children.Add(new Image { Source = cfgBmp, Width = 34, Height = 34, Margin = new Thickness(0, 0, 10, 0) });
            var titles = new StackPanel { Margin = new Thickness(0, 0, 14, 0), VerticalAlignment = VerticalAlignment.Center };
            titles.Children.Add(new TextBlock { Text = "AMURAN Configurator", FontSize = 15.5, FontWeight = FontWeights.Bold });
            titles.Children.Add(new TextBlock { Text = "Supporting Configuration Suite · Keys, Defaults, Network & Onboarding", FontSize = 11, Foreground = Theme.Muted });
            brandLeft.Children.Add(titles);

            brandLeft.Children.Add(NativeUI.MakeBadge(Icons.Shield, "Role: Master", "ok", out _roleBadgeText));
            brandLeft.Children.Add(NativeUI.MakeBadge(Icons.Key, "Active Key: None", "neutral", out _keyBadgeText));
            _relayBadge = NativeUI.MakeBadge(Icons.Relay, "Relay: Offline", "warn", out _relayBadgeText);
            brandLeft.Children.Add(_relayBadge);
            hdrDock.Children.Add(brandLeft);
            header.Child = hdrDock;
            DockPanel.SetDock(header, Dock.Top);
            shell.Children.Add(header);

            // FOOTER
            var footer = new Border { Background = Theme.Panel, BorderBrush = Theme.Border, BorderThickness = new Thickness(0, 1, 0, 0), Padding = new Thickness(18, 6, 18, 6) };
            var footDock = new DockPanel();
            var wm = new Border { Background = Theme.AccentDim, BorderBrush = Theme.BrushFrom("#4010B981"), BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(4), Padding = new Thickness(8, 2, 8, 2) };
            wm.Child = new TextBlock { Text = "DEVELOPED BY BK", Foreground = Theme.BrushFrom("#34D399"), FontSize = 11, FontWeight = FontWeights.Bold };
            DockPanel.SetDock(wm, Dock.Right);
            footDock.Children.Add(wm);
            var fTxt = new TextBlock { Foreground = Theme.Muted, FontSize = 11.5, VerticalAlignment = VerticalAlignment.Center };
            fTxt.Inlines.Add("AMURAN Configurator v3.1 (Native Desktop) · Reference Architecture: ");
            var hl = new Hyperlink(new Run("Veyon (GPLv2)")) { NavigateUri = new Uri("https://github.com/veyon/veyon"), Foreground = Theme.Accent };
            hl.RequestNavigate += (s, e) => NativeUI.OpenExternalUrl(e.Uri.AbsoluteUri);
            fTxt.Inlines.Add(hl);
            footDock.Children.Add(fTxt);
            footer.Child = footDock;
            DockPanel.SetDock(footer, Dock.Bottom);
            shell.Children.Add(footer);

            // BODY LAYOUT (LEFT NAV + MAIN CONTENT)
            var bodyGrid = new Grid();
            bodyGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(245) });
            bodyGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });

            var navBorder = new Border { Background = Theme.Panel, BorderBrush = Theme.Border, BorderThickness = new Thickness(0, 0, 1, 0), Padding = new Thickness(10, 14, 10, 14) };
            var navStack = new StackPanel();
            navStack.Children.Add(MakeNavButton("general", Icons.Gear, "General & Defaults"));
            navStack.Children.Add(MakeNavButton("keys", Icons.Key, "Authentication Keys"));
            navStack.Children.Add(MakeNavButton("onboarding", Icons.FileDoc, "Student Onboarding"));
            navStack.Children.Add(MakeNavButton("network", Icons.Globe, "Network & Computers"));
            navStack.Children.Add(MakeNavButton("security", Icons.Shield, "Security & Audit"));
            _bothNavBtn = MakeNavButton("both", Icons.Users, "Both Mode (Parent Master)");
            _bothNavBtn.Visibility = Visibility.Collapsed;
            navStack.Children.Add(_bothNavBtn);
            navBorder.Child = navStack;
            Grid.SetColumn(navBorder, 0);
            bodyGrid.Children.Add(navBorder);

            var contentHost = new Grid();
            var scroller = new ScrollViewer { VerticalScrollBarVisibility = ScrollBarVisibility.Auto, Padding = new Thickness(22, 18, 22, 18) };
            var sectionContainer = new Grid();
            sectionContainer.Children.Add(BuildGeneralSection());
            sectionContainer.Children.Add(BuildKeysSection());
            sectionContainer.Children.Add(BuildOnboardingSection());
            sectionContainer.Children.Add(BuildNetworkSection());
            sectionContainer.Children.Add(BuildSecuritySection());
            sectionContainer.Children.Add(BuildBothSection());
            scroller.Content = sectionContainer;
            contentHost.Children.Add(scroller);

            _toastBox = new Border
            {
                Background = Theme.Panel2,
                BorderBrush = Theme.Accent,
                BorderThickness = new Thickness(1),
                CornerRadius = new CornerRadius(8),
                Padding = new Thickness(14, 9, 14, 9),
                HorizontalAlignment = HorizontalAlignment.Right,
                VerticalAlignment = VerticalAlignment.Bottom,
                Margin = new Thickness(18),
                Visibility = Visibility.Collapsed
            };
            _toastText = new TextBlock { Foreground = Theme.BrushFrom("#D1FAE5"), FontSize = 12, FontWeight = FontWeights.SemiBold };
            _toastBox.Child = _toastText;
            contentHost.Children.Add(_toastBox);

            Grid.SetColumn(contentHost, 1);
            bodyGrid.Children.Add(contentHost);
            shell.Children.Add(bodyGrid);
            Content = shell;

            SwitchSection("general");
            var cfgTimer = new DispatcherTimer { Interval = TimeSpan.FromSeconds(3.5) };
            cfgTimer.Tick += async (s, e) => await RefreshStatusAsync();
            cfgTimer.Start();
            Loaded += async (s, e) => await RefreshStatusAsync();
        }

        private Button MakeNavButton(string secKey, string iconData, string label)
        {
            var btn = NativeUI.MakeButton(iconData, label, "normal", (s, e) => SwitchSection(secKey));
            btn.HorizontalContentAlignment = HorizontalAlignment.Left;
            btn.Margin = new Thickness(0, 0, 0, 6);
            btn.Padding = new Thickness(12, 9, 12, 9);
            _navButtons[secKey] = btn;
            return btn;
        }

        private async void SwitchSection(string secKey)
        {
            foreach (var kv in _navButtons)
            {
                bool active = kv.Key == secKey;
                kv.Value.Background = active ? Theme.Accent : Brushes.Transparent;
                kv.Value.BorderBrush = active ? Theme.Accent : Brushes.Transparent;
                var sp = kv.Value.Content as StackPanel;
                if (sp != null)
                {
                    foreach (var ch in sp.Children)
                    {
                        var tb = ch as TextBlock;
                        if (tb != null) tb.Foreground = active ? Theme.AccentDarkText : Theme.Muted;
                        var p = ch as System.Windows.Shapes.Path;
                        if (p != null) p.Stroke = active ? Theme.AccentDarkText : Theme.Muted;
                    }
                }
            }
            foreach (var kv in _sections)
            {
                kv.Value.Visibility = (kv.Key == secKey) ? Visibility.Visible : Visibility.Collapsed;
            }
            if (secKey == "keys") await LoadKeysAsync();
            if (secKey == "network") { await LoadDirectoryAsync(); await RefreshTransportStatusAsync(); }
            if (secKey == "security") await LoadAuditAsync();
            if (secKey == "both") await LoadBothPrivacyAsync();
        }

        private void ShowToast(string msg)
        {
            _toastText.Text = msg;
            _toastBox.Visibility = Visibility.Visible;
            var t = new DispatcherTimer { Interval = TimeSpan.FromSeconds(3.5) };
            t.Tick += (s, e) => { t.Stop(); _toastBox.Visibility = Visibility.Collapsed; };
            t.Start();
        }

        private void OpenMonitorApp()
        {
            string monExe = Path.Combine(_baseDir, "AMURAN-Monitor.exe");
            if (File.Exists(monExe))
            {
                Process.Start(new ProcessStartInfo { FileName = monExe, WorkingDirectory = _baseDir });
            }
            else
            {
                ShowToast("AMURAN-Monitor.exe not found in install directory.");
            }
        }

        private static ComboBox MakeCombo(params KeyValuePair<string, string>[] items)
        {
            var cb = new ComboBox { MinWidth = 210, FontSize = 12.5, Background = Theme.Panel2, Foreground = Theme.Text, BorderBrush = Theme.Border };
            const string comboTplXaml = @"
<ControlTemplate xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation'
                 xmlns:x='http://schemas.microsoft.com/winfx/2006/xaml'
                 TargetType='ComboBox'>
  <Grid>
    <ToggleButton x:Name='ToggleButton'
                  Focusable='False'
                  IsChecked='{Binding IsDropDownOpen, Mode=TwoWay, RelativeSource={RelativeSource TemplatedParent}}'
                  ClickMode='Press'
                  Background='#101915'
                  BorderBrush='#1B2B23'
                  BorderThickness='1'>
      <ToggleButton.Template>
        <ControlTemplate TargetType='ToggleButton'>
          <Border x:Name='Bd' Background='{TemplateBinding Background}' BorderBrush='{TemplateBinding BorderBrush}' BorderThickness='{TemplateBinding BorderThickness}' CornerRadius='6' Padding='10,6,8,6'>
            <Grid>
              <Grid.ColumnDefinitions>
                <ColumnDefinition Width='*'/>
                <ColumnDefinition Width='20'/>
              </Grid.ColumnDefinitions>
              <ContentPresenter Grid.Column='0' HorizontalAlignment='Left' VerticalAlignment='Center'
                                Content='{Binding SelectionBoxItem, RelativeSource={RelativeSource AncestorType=ComboBox}}'
                                ContentTemplate='{Binding SelectionBoxItemTemplate, RelativeSource={RelativeSource AncestorType=ComboBox}}'
                                TextElement.Foreground='#ECFDF5'/>
              <Path Grid.Column='1' HorizontalAlignment='Center' VerticalAlignment='Center' Fill='#7F9F8E' Data='M 0 0 L 4 4 L 8 0 Z'/>
            </Grid>
          </Border>
          <ControlTemplate.Triggers>
            <Trigger Property='IsMouseOver' Value='True'>
              <Setter TargetName='Bd' Property='BorderBrush' Value='#10B981'/>
            </Trigger>
          </ControlTemplate.Triggers>
        </ControlTemplate>
      </ToggleButton.Template>
    </ToggleButton>
    <Popup x:Name='Popup' Placement='Bottom' IsOpen='{TemplateBinding IsDropDownOpen}' AllowsTransparency='True' Focusable='False' PopupAnimation='Slide'>
      <Grid x:Name='DropDown' SnapsToDevicePixels='True' MinWidth='{TemplateBinding ActualWidth}' MaxHeight='{TemplateBinding MaxDropDownHeight}'>
        <Border x:Name='DropDownBorder' Background='#0B110E' BorderThickness='1' BorderBrush='#1B2B23' CornerRadius='6' Margin='0,2,0,0'/>
        <ScrollViewer Margin='3,4,3,4' SnapsToDevicePixels='True'>
          <StackPanel IsItemsHost='True' KeyboardNavigation.DirectionalNavigation='Contained'/>
        </ScrollViewer>
      </Grid>
    </Popup>
  </Grid>
</ControlTemplate>";
            const string itemStyleXaml = @"
<Style xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation'
       xmlns:x='http://schemas.microsoft.com/winfx/2006/xaml'
       TargetType='ComboBoxItem'>
  <Setter Property='Foreground' Value='#ECFDF5'/>
  <Setter Property='Background' Value='Transparent'/>
  <Setter Property='Padding' Value='10,6'/>
  <Setter Property='Template'>
    <Setter.Value>
      <ControlTemplate TargetType='ComboBoxItem'>
        <Border x:Name='Bd' Background='{TemplateBinding Background}' CornerRadius='4' Padding='{TemplateBinding Padding}'>
          <ContentPresenter TextElement.Foreground='{TemplateBinding Foreground}'/>
        </Border>
        <ControlTemplate.Triggers>
          <Trigger Property='IsHighlighted' Value='True'>
            <Setter TargetName='Bd' Property='Background' Value='#162B20'/>
          </Trigger>
          <Trigger Property='IsSelected' Value='True'>
            <Setter TargetName='Bd' Property='Background' Value='#162B20'/>
            <Setter Property='Foreground' Value='#10B981'/>
          </Trigger>
        </ControlTemplate.Triggers>
      </ControlTemplate>
    </Setter.Value>
  </Setter>
</Style>";
            cb.Template = (ControlTemplate)System.Windows.Markup.XamlReader.Parse(comboTplXaml);
            cb.ItemContainerStyle = (Style)System.Windows.Markup.XamlReader.Parse(itemStyleXaml);
            foreach (var it in items)
            {
                cb.Items.Add(new ComboBoxItem { Content = it.Value, Tag = it.Key });
            }
            if (cb.Items.Count > 0) cb.SelectedIndex = 0;
            return cb;
        }

        private static string SelectedComboTag(ComboBox cb, string fallback = "")
        {
            var it = cb.SelectedItem as ComboBoxItem;
            return (it != null && it.Tag != null) ? Convert.ToString(it.Tag) : fallback;
        }

        private static void SelectComboByTag(ComboBox cb, string tag)
        {
            foreach (ComboBoxItem it in cb.Items)
            {
                if (Convert.ToString(it.Tag) == tag) { cb.SelectedItem = it; return; }
            }
        }

        private static StackPanel LabeledField(string label, FrameworkElement ctrl)
        {
            var sp = new StackPanel { Margin = new Thickness(0, 0, 12, 10) };
            sp.Children.Add(new TextBlock { Text = label, Foreground = Theme.Muted, FontSize = 11.5, Margin = new Thickness(0, 0, 0, 4) });
            sp.Children.Add(ctrl);
            return sp;
        }

        private FrameworkElement BuildGeneralSection()
        {
            var root = new StackPanel();
            var inner = new StackPanel();
            inner.Children.Add(new TextBlock
            {
                Text = "Configure default values used across AMURAN Master, Onboarding exports, and endpoint connections.",
                Foreground = Theme.Muted,
                FontSize = 12,
                TextWrapping = TextWrapping.Wrap,
                Margin = new Thickness(0, 0, 0, 12)
            });

            var row = new WrapPanel { Margin = new Thickness(0, 0, 0, 10) };
            _defMasterId = NativeUI.MakeTextBox("master-...", 210);
            _defAgentPort = NativeUI.MakeTextBox("12100", 130);
            _defAgentPort.Text = "12100";
            _defLocation = NativeUI.MakeTextBox("Lab-01", 180);
            _defLocation.Text = "Lab-01";
            _defNetMode = MakeCombo(
                new KeyValuePair<string, string>("auto", "Any Network (WAN + LAN + Tailscale)"),
                new KeyValuePair<string, string>("lan_only", "LAN Only")
            );
            row.Children.Add(LabeledField("Master Station ID", _defMasterId));
            row.Children.Add(LabeledField("Default Agent LAN Port", _defAgentPort));
            row.Children.Add(LabeledField("Default Classroom / Location", _defLocation));
            row.Children.Add(LabeledField("Default Student Network Mode", _defNetMode));
            inner.Children.Add(row);

            inner.Children.Add(NativeUI.MakeButton(Icons.Save, "Save Default Settings", "primary", async (s, e) => await SaveDefaultsAsync()));
            root.Children.Add(NativeUI.MakePanelCard("General & Default Student Settings", Icons.Gear, inner));
            _sections["general"] = root;
            return root;
        }

        private FrameworkElement BuildKeysSection()
        {
            var root = new StackPanel();

            var genInner = new StackPanel();
            var genRow = new WrapPanel { Margin = new Thickness(0, 0, 0, 6) };
            _newKeyName = NativeUI.MakeTextBox("Key name (e.g. classroom1)", 210);
            _newKeyName.Margin = new Thickness(0, 0, 8, 4);
            genRow.Children.Add(_newKeyName);
            genRow.Children.Add(NativeUI.MakeButton(Icons.Save, "Generate & Save .amuranauth...", "primary", async (s, e) => await GenerateKeyAsync(true)));
            genRow.Children.Add(NativeUI.MakeButton(Icons.Plus, "Generate Key Only", "normal", async (s, e) => await GenerateKeyAsync(false)));
            genRow.Children.Add(NativeUI.MakeButton(Icons.Folder, "Import Real Veyon Keys (ProgramData\\Veyon\\keys)", "normal", async (s, e) => await ImportSystemKeysAsync()));
            genRow.Children.Add(NativeUI.MakeButton(Icons.Copy, "Copy Shared Room ID", "normal", (s, e) => CopyRoomId()));
            genInner.Children.Add(genRow);
            genInner.Children.Add(new TextBlock
            {
                Text = "Generate & Save .amuranauth... creates a 4096-bit RSA pair, binds a unique cryptographic Room Secret, and opens Windows Save As to save directly to USB or Desktop.",
                Foreground = Theme.Muted,
                FontSize = 11.5,
                TextWrapping = TextWrapping.Wrap
            });
            root.Children.Add(NativeUI.MakePanelCard("1. Generate New 4096-bit RSA Key Pair (AMURAN + Veyon PEM)", Icons.Key, genInner));

            var pemInner = new StackPanel();
            var pemRow = new WrapPanel { Margin = new Thickness(0, 0, 0, 8) };
            _importKeyName = NativeUI.MakeTextBox("Key name", 200);
            _importKeyName.Margin = new Thickness(0, 0, 8, 4);
            pemRow.Children.Add(_importKeyName);
            pemRow.Children.Add(NativeUI.MakeButton(Icons.Folder, "Browse .PEM File...", "normal", (s, e) => BrowsePemFile()));
            pemRow.Children.Add(NativeUI.MakeButton(Icons.Check, "Import PEM", "primary", async (s, e) => await ImportPemAsync()));
            pemInner.Children.Add(pemRow);
            _importPemText = NativeUI.MakeTextBox("Paste -----BEGIN PRIVATE KEY----- or -----BEGIN PUBLIC KEY----- PEM here...", 400);
            _importPemText.AcceptsReturn = true;
            _importPemText.Height = 84;
            _importPemText.TextWrapping = TextWrapping.Wrap;
            _importPemText.VerticalScrollBarVisibility = ScrollBarVisibility.Auto;
            pemInner.Children.Add(_importPemText);
            root.Children.Add(NativeUI.MakePanelCard("2. Import Real Veyon .PEM Key File", Icons.Upload, pemInner));

            var listInner = new StackPanel();
            _keysListHost = new StackPanel();
            listInner.Children.Add(_keysListHost);
            root.Children.Add(NativeUI.MakePanelCard("3. Installed Authentication Keys", Icons.FileDoc, listInner));

            _sections["keys"] = root;
            return root;
        }

        private FrameworkElement BuildOnboardingSection()
        {
            var root = new StackPanel();
            var inner = new StackPanel();
            inner.Children.Add(new TextBlock
            {
                Text = "Bundle your Primary Master public key, unique per-room HMAC Secret, Cross-ISP transport policy, Import Password, and optional Co-Master key into one file.",
                Foreground = Theme.Muted,
                FontSize = 12,
                TextWrapping = TextWrapping.Wrap,
                Margin = new Thickness(0, 0, 0, 12)
            });

            var row1 = new WrapPanel();
            _docKeyName = NativeUI.MakeTextBox("Primary Key (blank = active)", 190);
            _docRelayUrl = NativeUI.MakeTextBox("Relay URL (e.g. ws://127.0.0.1:8443)", 260);
            _docLocation = NativeUI.MakeTextBox("Classroom / Location", 160);
            _docLocation.Text = "Lab-01";
            row1.Children.Add(LabeledField("Primary Key", _docKeyName));
            row1.Children.Add(LabeledField("Relay URL", _docRelayUrl));
            row1.Children.Add(LabeledField("Classroom / Location", _docLocation));
            inner.Children.Add(row1);

            var row2 = new WrapPanel();
            var pwHost = new StackPanel { Orientation = Orientation.Horizontal };
            _docImportPwBox = new PasswordBox { Width = 220, Padding = new Thickness(9, 6, 9, 6), Background = Theme.InputBg, Foreground = Theme.Text, BorderBrush = Theme.Border, Margin = new Thickness(0, 0, 4, 0) };
            _docImportPwPlain = NativeUI.MakeTextBox("", 220);
            _docImportPwPlain.Visibility = Visibility.Collapsed;
            _docImportPwPlain.Margin = new Thickness(0, 0, 4, 0);
            pwHost.Children.Add(_docImportPwBox);
            pwHost.Children.Add(_docImportPwPlain);
            var eye = NativeUI.MakeButton(Icons.Eye, "", "normal", (s, e) =>
            {
                _showDocPw = !_showDocPw;
                if (_showDocPw) { _docImportPwPlain.Text = _docImportPwBox.Password; _docImportPwBox.Visibility = Visibility.Collapsed; _docImportPwPlain.Visibility = Visibility.Visible; }
                else { _docImportPwBox.Password = _docImportPwPlain.Text; _docImportPwPlain.Visibility = Visibility.Collapsed; _docImportPwBox.Visibility = Visibility.Visible; }
            }, "Show / Hide Password");
            eye.Margin = new Thickness(0);
            pwHost.Children.Add(eye);

            _docFormat = MakeCombo(
                new KeyValuePair<string, string>("amuran", "AMURAN Auth (.amuranauth — Primary)"),
                new KeyValuePair<string, string>("veyon", "Veyon Compatibility (.veyonauth)")
            );
            _docTransport = MakeCombo(
                new KeyValuePair<string, string>("auto", "Auto (LAN + Relay)"),
                new KeyValuePair<string, string>("tailscale", "Tailscale Mesh (Ask Permission)"),
                new KeyValuePair<string, string>("cloudflare", "Cloudflare Tunnel (Cross-ISP)")
            );
            _docNetworkMode = MakeCombo(
                new KeyValuePair<string, string>("auto", "Any Network (WAN + LAN + Tailscale)"),
                new KeyValuePair<string, string>("lan_only", "LAN Only")
            );
            row2.Children.Add(LabeledField("Import & Uninstall Password (recommended)", pwHost));
            row2.Children.Add(LabeledField("File Format", _docFormat));
            row2.Children.Add(LabeledField("Transport Policy", _docTransport));
            row2.Children.Add(LabeledField("Network Mode", _docNetworkMode));
            inner.Children.Add(row2);

            var row3 = new WrapPanel { Margin = new Thickness(0, 4, 0, 8) };
            _docCoMasterName = NativeUI.MakeTextBox("Optional Co-Master Key Name", 190);
            _docCoMasterName.Margin = new Thickness(0, 0, 8, 4);
            row3.Children.Add(_docCoMasterName);
            row3.Children.Add(NativeUI.MakeButton(Icons.Folder, "Pick Co-Master PEM...", "normal", (s, e) => BrowseCoMasterPem()));
            row3.Children.Add(NativeUI.MakeButton(Icons.Save, "Create & Save As...", "primary", async (s, e) => await CreateAndSaveOnboardingAsync()));
            row3.Children.Add(NativeUI.MakeButton(Icons.Download, "Export Android Bundle (.amuranmaster)...", "normal", async (s, e) => await ExportAndroidBundleAsync()));
            row3.Children.Add(NativeUI.MakeButton(Icons.FileDoc, "Preview JSON", "normal", async (s, e) => await PreviewOnboardingAsync()));
            inner.Children.Add(row3);

            _docCoMasterPem = NativeUI.MakeTextBox("(Optional) Paste Co-Master Public Key PEM here...", 400);
            _docCoMasterPem.AcceptsReturn = true;
            _docCoMasterPem.Height = 64;
            _docCoMasterPem.Margin = new Thickness(0, 0, 0, 8);
            inner.Children.Add(_docCoMasterPem);

            _docPreview = NativeUI.MakeTextBox("", 400);
            _docPreview.IsReadOnly = true;
            _docPreview.AcceptsReturn = true;
            _docPreview.Height = 135;
            _docPreview.FontFamily = new FontFamily("Consolas");
            _docPreview.VerticalScrollBarVisibility = ScrollBarVisibility.Auto;
            inner.Children.Add(_docPreview);

            root.Children.Add(NativeUI.MakePanelCard("Create Student Onboarding Document (.amuranauth Primary / .veyonauth)", Icons.FileDoc, inner));
            _sections["onboarding"] = root;
            return root;
        }

        private FrameworkElement BuildNetworkSection()
        {
            var root = new StackPanel();

            var crossInner = new StackPanel();
            crossInner.Children.Add(new TextBlock
            {
                Text = "Nothing is downloaded without your explicit permission. Once permitted, AMURAN automates setup, firewall ports (8443/12100/12101), and uniquely binds your Room Secret.",
                Foreground = Theme.Muted,
                FontSize = 12,
                TextWrapping = TextWrapping.Wrap,
                Margin = new Thickness(0, 0, 0, 10)
            });
            var crossRow = new WrapPanel { VerticalAlignment = VerticalAlignment.Center };
            _tsStatusBadge = NativeUI.MakeBadge(Icons.Mesh, "Tailscale: Checking...", "neutral", out _tsStatusText);
            crossRow.Children.Add(_tsStatusBadge);
            crossRow.Children.Add(NativeUI.MakeButton(Icons.Mesh, "Setup Tailscale (Ask Permission)", "primary", async (s, e) => await SetupTailscaleAsync()));
            _cfStatusBadge = NativeUI.MakeBadge(Icons.Cloud, "Cloudflare: Checking...", "neutral", out _cfStatusText);
            crossRow.Children.Add(_cfStatusBadge);
            crossRow.Children.Add(NativeUI.MakeButton(Icons.Cloud, "Start Cloudflare Tunnel (Ask Permission)", "primary", async (s, e) => await SetupCloudflareAsync()));
            crossRow.Children.Add(NativeUI.MakeButton(Icons.Refresh, "Refresh Status", "normal", async (s, e) => await RefreshTransportStatusAsync()));
            crossInner.Children.Add(crossRow);
            _tsLoginHost = new StackPanel { Margin = new Thickness(0, 6, 0, 0) };
            crossInner.Children.Add(_tsLoginHost);
            root.Children.Add(NativeUI.MakePanelCard("Cross-ISP Automation (Permission-Gated Tailscale & Cloudflare)", Icons.Globe, crossInner));

            var relayInner = new StackPanel();
            var rRow = new WrapPanel();
            _relayUrlInput = NativeUI.MakeTextBox("ws://127.0.0.1:8443", 250);
            _roomIdInput = NativeUI.MakeTextBox("Co-Master Room ID (blank = Active)", 240);
            _roomSecretInput = NativeUI.MakeTextBox("Co-Master Room Secret", 220);
            rRow.Children.Add(LabeledField("Relay URL", _relayUrlInput));
            rRow.Children.Add(LabeledField("Room ID Override", _roomIdInput));
            rRow.Children.Add(LabeledField("Room Secret Override", _roomSecretInput));
            relayInner.Children.Add(rRow);
            var rBtns = new WrapPanel();
            rBtns.Children.Add(NativeUI.MakeButton(Icons.Check, "Save & Connect", "primary", async (s, e) => await SaveRelayAsync()));
            rBtns.Children.Add(NativeUI.MakeButton(Icons.Copy, "Copy Room ID + Secret", "normal", async (s, e) => await CopyRoomCredentialsAsync()));
            relayInner.Children.Add(rBtns);
            root.Children.Add(NativeUI.MakePanelCard("WAN Cross-ISP Relay Configuration", Icons.Relay, relayInner));

            var dirInner = new StackPanel();
            var dRow = new WrapPanel { Margin = new Thickness(0, 0, 0, 8) };
            _compName = NativeUI.MakeTextBox("PC Name (e.g. Lab-PC-01)", 160);
            _compHost = NativeUI.MakeTextBox("LAN IP or Tailscale 100.x.y.z", 180);
            _compPort = NativeUI.MakeTextBox("12100", 80);
            _compPort.Text = "12100";
            _compMac = NativeUI.MakeTextBox("MAC (for WOL)", 140);
            dRow.Children.Add(LabeledField("Name", _compName));
            dRow.Children.Add(LabeledField("Host / IP", _compHost));
            dRow.Children.Add(LabeledField("Port", _compPort));
            dRow.Children.Add(LabeledField("MAC Address", _compMac));
            dirInner.Children.Add(dRow);
            var dBtns = new WrapPanel { Margin = new Thickness(0, 0, 0, 10) };
            dBtns.Children.Add(NativeUI.MakeButton(Icons.Plus, "Add & Connect", "primary", async (s, e) => await AddComputerAsync()));
            dBtns.Children.Add(NativeUI.MakeButton(Icons.Scan, "Scan LAN (UDP :12101)", "normal", async (s, e) => await ScanLanAsync()));
            dirInner.Children.Add(dBtns);
            _dirListHost = new StackPanel();
            dirInner.Children.Add(_dirListHost);
            root.Children.Add(NativeUI.MakePanelCard("LAN / Tailscale Computer Directory", Icons.Monitor, dirInner));

            _sections["network"] = root;
            return root;
        }

        private FrameworkElement BuildSecuritySection()
        {
            var root = new StackPanel();
            var inner = new StackPanel();
            _auditListHost = new StackPanel();
            inner.Children.Add(_auditListHost);
            root.Children.Add(NativeUI.MakePanelCard("AMURAN Monitor — Live Security Posture", Icons.Shield, inner));
            _sections["security"] = root;
            return root;
        }

        private FrameworkElement BuildBothSection()
        {
            var root = new StackPanel();
            var inner = new StackPanel();
            inner.Children.Add(new TextBlock
            {
                Text = "Available strictly because this PC was installed in Both (Master + Student) mode.",
                Foreground = Theme.Muted,
                FontSize = 12,
                Margin = new Thickness(0, 0, 0, 10)
            });
            _bothStatusText = new TextBlock { Text = "Checking local endpoint...", Foreground = Theme.Text, FontSize = 12.5, Margin = new Thickness(0, 0, 0, 8) };
            inner.Children.Add(_bothStatusText);
            _bothStartBtn = NativeUI.MakeButton(Icons.Play, "Start / Resume Local Student Agent", "primary", async (s, e) => await StartLocalBothAgentAsync());
            _bothStartBtn.Visibility = Visibility.Collapsed;
            _bothStartBtn.Margin = new Thickness(0, 0, 0, 10);
            inner.Children.Add(_bothStartBtn);
            _bothCont = NativeUI.MakeCheckBox("Allow Continuous Screen Monitoring by Parent Master", true);
            _bothPause = NativeUI.MakeCheckBox("Pause Screen Sharing to Parent Master", false);
            _bothRemote = NativeUI.MakeCheckBox("Allow Parent Master Remote Control (Mouse, Keyboard, Apps)", true);
            inner.Children.Add(_bothCont);
            inner.Children.Add(_bothPause);
            inner.Children.Add(_bothRemote);
            var applyBtn = NativeUI.MakeButton(Icons.Check, "Apply Parent Master Privacy Settings", "primary", async (s, e) => await SaveBothPrivacyAsync());
            applyBtn.Margin = new Thickness(0, 10, 0, 14);
            inner.Children.Add(applyBtn);

            inner.Children.Add(new Border { Height = 1, Background = Theme.Border, Margin = new Thickness(0, 4, 0, 14) });
            inner.Children.Add(new TextBlock { Text = "Authorize Master Key (PC Master or Android Master .amuranauth / .veyonauth)", FontWeight = FontWeights.Bold, FontSize = 13.5, Margin = new Thickness(0, 0, 0, 8) });
            var bRow = new WrapPanel { VerticalAlignment = VerticalAlignment.Center };
            bRow.Children.Add(NativeUI.MakeButton(Icons.Folder, "Pick Auth File...", "normal", (s, e) =>
            {
                var ofd = new System.Windows.Forms.OpenFileDialog { Filter = "AMURAN & Veyon Auth (*.amuranauth;*.veyonauth;*.pem)|*.amuranauth;*.veyonauth;*.pem|All (*.*)|*.*" };
                if (ofd.ShowDialog() == System.Windows.Forms.DialogResult.OK)
                {
                    _bothDocPath = ofd.FileName;
                    _bothDocPathLbl.Text = ofd.SafeFileName;
                }
            }));
            _bothDocPathLbl = new TextBlock { Text = "No file chosen", Foreground = Theme.Muted, FontSize = 12, VerticalAlignment = VerticalAlignment.Center, Margin = new Thickness(0, 0, 10, 4) };
            bRow.Children.Add(_bothDocPathLbl);
            _bothDocPw = new PasswordBox { Width = 180, Padding = new Thickness(9, 6, 9, 6), Background = Theme.InputBg, Foreground = Theme.Text, BorderBrush = Theme.Border, Margin = new Thickness(0, 0, 4, 4) };
            _bothDocPwPlain = NativeUI.MakeTextBox("", 180);
            _bothDocPwPlain.Visibility = Visibility.Collapsed;
            _bothDocPwPlain.Margin = new Thickness(0, 0, 4, 4);
            bRow.Children.Add(_bothDocPw);
            bRow.Children.Add(_bothDocPwPlain);
            bRow.Children.Add(NativeUI.MakeButton(Icons.Eye, "", "normal", (s, e) =>
            {
                _showBothPw = !_showBothPw;
                if (_showBothPw) { _bothDocPwPlain.Text = _bothDocPw.Password; _bothDocPw.Visibility = Visibility.Collapsed; _bothDocPwPlain.Visibility = Visibility.Visible; }
                else { _bothDocPw.Password = _bothDocPwPlain.Text; _bothDocPwPlain.Visibility = Visibility.Collapsed; _bothDocPw.Visibility = Visibility.Visible; }
            }));
            bRow.Children.Add(NativeUI.MakeButton(Icons.Key, "Authorize Master Key", "primary", async (s, e) => await ImportParentDocAsync()));
            inner.Children.Add(bRow);

            root.Children.Add(NativeUI.MakePanelCard("Both Mode — Monitoring Consent & Authorized Masters", Icons.Users, inner));
            _sections["both"] = root;
            return root;
        }

        private async Task RefreshStatusAsync()
        {
            try
            {
                var d = await _api.GetJson("/api/status");
                _roomId = ApiClient.Str(d, "room_id");
                _installRole = ApiClient.Str(d, "install_role", _role);
                bool relayOn = ApiClient.Bool(d, "relay_connected", false);
                NativeUI.UpdateBadge(_relayBadge, relayOn ? "Relay: Connected" : "Relay: Offline", relayOn ? "ok" : "warn");

                string ak = ApiClient.Str(d, "active_key");
                _keyBadgeText.Text = string.IsNullOrEmpty(ak) ? "Active Key: None" : ("Active Key: " + ak);
                _roleBadgeText.Text = _installRole == "both" ? "Role: Both (Master + Student)" : "Role: Master Console";
                _bothNavBtn.Visibility = (_installRole == "both") ? Visibility.Visible : Visibility.Collapsed;

                if (string.IsNullOrEmpty(_defMasterId.Text)) _defMasterId.Text = ApiClient.Str(d, "master_id");
                int dp = ApiClient.Int(d, "default_agent_port", 12100);
                _defAgentPort.Text = dp.ToString();
                string dl = ApiClient.Str(d, "default_location", "Lab-01");
                _defLocation.Text = dl;
                if (_docLocation.Text == "Lab-01") _docLocation.Text = dl;

                string dnm = ApiClient.Str(d, "default_network_mode", "auto");
                SelectComboByTag(_defNetMode, dnm);
                SelectComboByTag(_docNetworkMode, dnm);

                string rUrl = ApiClient.Str(d, "relay_url");
                if (string.IsNullOrEmpty(_relayUrlInput.Text)) _relayUrlInput.Text = rUrl;
                if (string.IsNullOrEmpty(_docRelayUrl.Text)) _docRelayUrl.Text = rUrl;
                string pt = ApiClient.Str(d, "preferred_transport");
                if (!string.IsNullOrEmpty(pt)) SelectComboByTag(_docTransport, pt);
                string afp = ApiClient.Str(d, "active_fingerprint");
                if (!string.IsNullOrEmpty(_roomId) && !string.IsNullOrEmpty(afp) && _roomId != afp) _roomIdInput.Text = _roomId;
            }
            catch { }
        }

        private async Task SaveDefaultsAsync()
        {
            int port = 12100;
            int.TryParse(_defAgentPort.Text, out port);
            var d = await _api.PostJson("/api/config/defaults", new Dictionary<string, object>
            {
                { "master_id", _defMasterId.Text.Trim() },
                { "default_agent_port", port > 0 ? port : 12100 },
                { "default_location", _defLocation.Text.Trim() },
                { "default_network_mode", SelectedComboTag(_defNetMode, "auto") }
            });
            string err = ApiClient.Str(d, "error");
            ShowToast(string.IsNullOrEmpty(err) ? "Saved General & Default configuration" : err);
            await RefreshStatusAsync();
        }

        private async Task LoadKeysAsync()
        {
            var d = await _api.GetJson("/api/keys");
            string activeKey = ApiClient.Str(d, "active_key");
            _keysListHost.Children.Clear();

            var keys = d.ContainsKey("keys") ? d["keys"] as ArrayList : null;
            if (keys == null || keys.Count == 0)
            {
                _keysListHost.Children.Add(new TextBlock { Text = "No keys installed yet. Generate a 4096-bit RSA key above.", Foreground = Theme.Muted, FontSize = 12.5 });
                return;
            }
            foreach (Dictionary<string, object> k in keys)
            {
                string name = ApiClient.Str(k, "name");
                string ktype = ApiClient.Str(k, "type");
                string bits = ApiClient.Str(k, "bits");
                string fp = ApiClient.Str(k, "fingerprint");
                bool isAct = (ktype == "private" && name == activeKey);

                var rowCard = new Border { Background = Theme.Panel2, BorderBrush = Theme.Border, BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(7), Padding = new Thickness(12, 9, 12, 9), Margin = new Thickness(0, 0, 0, 7) };
                var dock = new DockPanel();
                var actions = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
                if (ktype == "private")
                {
                    actions.Children.Add(NativeUI.MakeButton(Icons.Check, "Set Active", "normal", async (s, e) =>
                    {
                        await _api.PostJson("/api/keys/active", new Dictionary<string, object> { { "name", name } });
                        await LoadKeysAsync();
                        await RefreshStatusAsync();
                    }));
                }
                actions.Children.Add(NativeUI.MakeButton(Icons.Download, "Export PEM", "normal", async (s, e) =>
                {
                    var sfd = new System.Windows.Forms.SaveFileDialog { FileName = string.Format("{0}_{1}_key.pem", name, ktype), Filter = "PEM Key (*.pem)|*.pem" };
                    if (sfd.ShowDialog() == System.Windows.Forms.DialogResult.OK)
                    {
                        byte[] bytes = await _api.GetBytes("/api/keys/export?name=" + Uri.EscapeDataString(name) + "&type=" + ktype);
                        File.WriteAllBytes(sfd.FileName, bytes);
                        ShowToast("Exported PEM to " + sfd.FileName);
                    }
                }));
                actions.Children.Add(NativeUI.MakeButton(Icons.Trash, "Delete", "danger", async (s, e) =>
                {
                    if (!NativeUI.ShowConfirmDialog(this, "Delete Key", string.Format("Delete {0} key \"{1}\" from your keystore?", ktype, name), "Delete Key", true)) return;
                    await _api.Delete("/api/keys?name=" + Uri.EscapeDataString(name) + "&type=" + ktype);
                    await LoadKeysAsync();
                    await RefreshStatusAsync();
                }));
                DockPanel.SetDock(actions, Dock.Right);
                dock.Children.Add(actions);

                var info = new StackPanel { VerticalAlignment = VerticalAlignment.Center };
                var top = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
                top.Children.Add(new TextBlock { Text = string.Format("{0} ({1}, {2}-bit)", name, ktype, bits), FontWeight = FontWeights.Bold, FontSize = 13, Margin = new Thickness(0, 0, 8, 0) });
                if (isAct)
                {
                    TextBlock bTxt;
                    top.Children.Add(NativeUI.MakeBadge(Icons.Check, "Active", "ok", out bTxt));
                }
                info.Children.Add(top);
                info.Children.Add(new TextBlock { Text = "SHA-256: " + fp, Foreground = Theme.Muted, FontFamily = new FontFamily("Consolas"), FontSize = 11, Margin = new Thickness(0, 2, 0, 0) });
                dock.Children.Add(info);

                rowCard.Child = dock;
                _keysListHost.Children.Add(rowCard);
            }
        }

        private async Task GenerateKeyAsync(bool askSave)
        {
            string name = _newKeyName.Text.Trim();
            if (string.IsNullOrEmpty(name)) { ShowToast("Enter a key name first"); return; }
            ShowToast("Generating 4096-bit RSA key pair...");
            var d = await _api.PostJson("/api/keys/generate", new Dictionary<string, object>
            {
                { "name", name },
                { "save_dialog", askSave },
                { "relay_url", _docRelayUrl.Text.Trim() },
                { "location", _docLocation.Text.Trim() },
                { "network_mode", SelectedComboTag(_docNetworkMode, "auto") },
                { "preferred_transport", SelectedComboTag(_docTransport, "auto") },
                { "format", SelectedComboTag(_docFormat, "amuran") }
            });
            string err = ApiClient.Str(d, "error");
            if (!string.IsNullOrEmpty(err)) { ShowToast(err); return; }
            string sp = ApiClient.Str(d, "saved_path");
            ShowToast(!string.IsNullOrEmpty(sp) ? ("Generated \"" + name + "\" & saved to " + sp) : ("Generated 4096-bit RSA key \"" + name + "\""));
            await LoadKeysAsync();
            await RefreshStatusAsync();
        }

        private async Task ImportSystemKeysAsync()
        {
            var d = await _api.PostJson("/api/keys/import-system", new Dictionary<string, object>());
            string err = ApiClient.Str(d, "error");
            if (!string.IsNullOrEmpty(err)) { ShowToast(err); return; }
            int n = (d.ContainsKey("imported") && d["imported"] is ArrayList) ? ((ArrayList)d["imported"]).Count : 0;
            ShowToast(string.Format("Imported {0} key(s) from C:\\ProgramData\\Veyon\\keys", n));
            await LoadKeysAsync();
            await RefreshStatusAsync();
        }

        private void CopyRoomId()
        {
            if (string.IsNullOrEmpty(_roomId)) { ShowToast("Generate or activate a key first"); return; }
            Clipboard.SetText(_roomId);
            ShowToast("Copied Shared Room ID to clipboard!");
        }

        private void BrowsePemFile()
        {
            var ofd = new System.Windows.Forms.OpenFileDialog { Filter = "PEM Key (*.pem)|*.pem|All (*.*)|*.*" };
            if (ofd.ShowDialog() == System.Windows.Forms.DialogResult.OK)
            {
                if (string.IsNullOrEmpty(_importKeyName.Text))
                {
                    _importKeyName.Text = Path.GetFileNameWithoutExtension(ofd.FileName).Replace("_private_key", "").Replace("_public_key", "");
                }
                _importPemText.Text = File.ReadAllText(ofd.FileName);
            }
        }

        private async Task ImportPemAsync()
        {
            string name = _importKeyName.Text.Trim();
            string pem = _importPemText.Text.Trim();
            if (string.IsNullOrEmpty(name) || string.IsNullOrEmpty(pem)) { ShowToast("Provide key name and PEM data"); return; }
            var d = await _api.PostJson("/api/keys/import", new Dictionary<string, object> { { "name", name }, { "pem_data", pem } });
            string err = ApiClient.Str(d, "error");
            if (!string.IsNullOrEmpty(err)) { ShowToast(err); return; }
            ShowToast(string.Format("Imported {0} key \"{1}\"", ApiClient.Str(d, "type"), ApiClient.Str(d, "name")));
            await LoadKeysAsync();
            await RefreshStatusAsync();
        }

        private void BrowseCoMasterPem()
        {
            var ofd = new System.Windows.Forms.OpenFileDialog { Filter = "PEM Public Key (*.pem)|*.pem|All (*.*)|*.*" };
            if (ofd.ShowDialog() == System.Windows.Forms.DialogResult.OK)
            {
                if (string.IsNullOrEmpty(_docCoMasterName.Text))
                {
                    _docCoMasterName.Text = Path.GetFileNameWithoutExtension(ofd.FileName).Replace("_public_key", "").Replace("_private_key", "");
                }
                _docCoMasterPem.Text = File.ReadAllText(ofd.FileName);
            }
        }

        private Dictionary<string, object> BuildOnboardingPayload()
        {
            return new Dictionary<string, object>
            {
                { "key_name", _docKeyName.Text.Trim() },
                { "relay_url", _docRelayUrl.Text.Trim() },
                { "location", _docLocation.Text.Trim() },
                { "import_password", _showDocPw ? _docImportPwPlain.Text : _docImportPwBox.Password },
                { "network_mode", SelectedComboTag(_docNetworkMode, "auto") },
                { "preferred_transport", SelectedComboTag(_docTransport, "auto") },
                { "format", SelectedComboTag(_docFormat, "amuran") },
                { "comaster_name", _docCoMasterName.Text.Trim() },
                { "comaster_pem", _docCoMasterPem.Text.Trim() }
            };
        }

        private async Task CreateAndSaveOnboardingAsync()
        {
            var d = await _api.PostJson("/api/onboarding/save-as", BuildOnboardingPayload());
            string err = ApiClient.Str(d, "error");
            if (!string.IsNullOrEmpty(err)) { ShowToast(err); return; }
            if (ApiClient.Bool(d, "canceled", false)) { ShowToast("Save As canceled"); return; }
            ShowToast("Saved onboarding file directly to: " + ApiClient.Str(d, "path"));
            await PreviewOnboardingAsync();
        }

        private async Task ExportAndroidBundleAsync()
        {
            var payload = new Dictionary<string, object>
            {
                { "key_name", _docKeyName.Text.Trim() },
                { "relay_url", _docRelayUrl.Text.Trim() },
                { "location", _docLocation.Text.Trim() },
                { "password", _showDocPw ? _docImportPwPlain.Text : _docImportPwBox.Password }
            };
            var d = await _api.PostJson("/api/master-bundle/save-as", payload);
            string err = ApiClient.Str(d, "error");
            if (!string.IsNullOrEmpty(err)) { ShowToast(err); return; }
            if (ApiClient.Bool(d, "canceled", false)) { ShowToast("Android bundle export canceled"); return; }
            ShowToast("Exported Android View-Only Master Bundle to: " + ApiClient.Str(d, "path"));
        }

        private async Task PreviewOnboardingAsync()
        {
            var doc = await _api.PostJson("/api/onboarding/create", BuildOnboardingPayload());
            string err = ApiClient.Str(doc, "error");
            if (!string.IsNullOrEmpty(err)) { ShowToast(err); return; }
            _docPreview.Text = BackendManager.Json.Serialize(doc);
            ShowToast("Generated preview (" + ApiClient.Str(doc, "format") + ")");
        }

        private async Task RefreshTransportStatusAsync()
        {
            try
            {
                var d = await _api.GetJson("/api/transport/status");
                string tsIp = ApiClient.Str(d, "tailscale_ip");
                bool tsInst = ApiClient.Bool(d, "tailscale_installed", false);
                NativeUI.UpdateBadge(_tsStatusBadge, !string.IsNullOrEmpty(tsIp) ? ("Tailscale: " + tsIp) : (tsInst ? "Tailscale: Installed (Signed Out)" : "Tailscale: Not Installed"), !string.IsNullOrEmpty(tsIp) ? "ok" : "neutral");

                string cfUrl = ApiClient.Str(d, "cloudflared_url");
                bool cfInst = ApiClient.Bool(d, "cloudflared_installed", false);
                NativeUI.UpdateBadge(_cfStatusBadge, !string.IsNullOrEmpty(cfUrl) ? ("Cloudflare: " + cfUrl) : (cfInst ? "Cloudflare: Installed (Stopped)" : "Cloudflare: Not Installed"), !string.IsNullOrEmpty(cfUrl) ? "ok" : "neutral");
            }
            catch { }
        }

        private async Task SetupTailscaleAsync()
        {
            if (!NativeUI.ShowConfirmDialog(this, "Tailscale Setup Permission", "Grant permission for AMURAN Monitor to install Tailscale (if missing), open firewall ports (8443/12100/12101), and connect this PC for cross-ISP monitoring?", "Allow & Setup Tailscale"))
            {
                return;
            }
            ShowToast("Setting up Tailscale (permission granted)...");
            _tsLoginHost.Children.Clear();
            var d = await _api.PostJson("/api/transport/tailscale", new Dictionary<string, object> { { "confirm_permission", true }, { "auto_apply", true } });
            if (!ApiClient.Bool(d, "ok", false))
            {
                ShowToast("Tailscale error: " + ApiClient.Str(d, "error", "failed"));
                return;
            }
            string loginUrl = ApiClient.Str(d, "login_url");
            string rUrl = ApiClient.Str(d, "relay_url");
            if (ApiClient.Bool(d, "needs_auth", false) && !string.IsNullOrEmpty(loginUrl))
            {
                _tsLoginHost.Children.Add(NativeUI.MakeButton(Icons.External, "Open Tailscale Login in Default Browser", "normal", (s, e) => NativeUI.OpenExternalUrl(loginUrl)));
            }
            if (!string.IsNullOrEmpty(rUrl))
            {
                _relayUrlInput.Text = rUrl;
                _docRelayUrl.Text = rUrl;
                SelectComboByTag(_docTransport, "tailscale");
                ShowToast("Tailscale Relay active: " + rUrl);
            }
            await RefreshTransportStatusAsync();
            await RefreshStatusAsync();
        }

        private async Task SetupCloudflareAsync()
        {
            if (!NativeUI.ShowConfirmDialog(this, "Cloudflare Tunnel Permission", "Grant permission for AMURAN Monitor to install Cloudflare Tunnel CLI (if missing) and open an encrypted HTTPS tunnel for cross-ISP monitoring?", "Allow & Start Tunnel"))
            {
                return;
            }
            ShowToast("Starting Cloudflare Tunnel (permission granted)...");
            var d = await _api.PostJson("/api/transport/cloudflare", new Dictionary<string, object> { { "confirm_permission", true }, { "auto_apply", true } });
            if (!ApiClient.Bool(d, "ok", false))
            {
                ShowToast("Cloudflare error: " + ApiClient.Str(d, "error", "failed"));
                return;
            }
            string rUrl = ApiClient.Str(d, "relay_url");
            if (!string.IsNullOrEmpty(rUrl))
            {
                _relayUrlInput.Text = rUrl;
                _docRelayUrl.Text = rUrl;
                SelectComboByTag(_docTransport, "cloudflare");
                ShowToast("Cloudflare Relay ready: " + rUrl);
            }
            await RefreshTransportStatusAsync();
            await RefreshStatusAsync();
        }

        private async Task SaveRelayAsync()
        {
            await _api.PostJson("/api/config/relay", new Dictionary<string, object>
            {
                { "relay_url", _relayUrlInput.Text.Trim() },
                { "room_id", _roomIdInput.Text.Trim() },
                { "room_secret", _roomSecretInput.Text.Trim() }
            });
            ShowToast("Updated Relay & Room configuration");
            await RefreshStatusAsync();
        }

        private async Task CopyRoomCredentialsAsync()
        {
            var d = await _api.GetJson("/api/room/credentials");
            if (string.IsNullOrEmpty(ApiClient.Str(d, "room_id"))) { ShowToast("Generate or activate a key first"); return; }
            Clipboard.SetText(BackendManager.Json.Serialize(new Dictionary<string, object>
            {
                { "room_id", ApiClient.Str(d, "room_id") },
                { "room_secret", ApiClient.Str(d, "room_secret") },
                { "relay_url", ApiClient.Str(d, "relay_url") }
            }));
            ShowToast("Copied unique Room ID + Room Secret for Co-Master!");
        }

        private async Task LoadDirectoryAsync()
        {
            var d = await _api.GetJson("/api/computers");
            _dirListHost.Children.Clear();
            var list = d.ContainsKey("directory") ? d["directory"] as ArrayList : null;
            if (list == null || list.Count == 0)
            {
                _dirListHost.Children.Add(new TextBlock { Text = "No manual LAN/Tailscale endpoints saved yet.", Foreground = Theme.Muted, FontSize = 12.5 });
                return;
            }
            foreach (Dictionary<string, object> c in list)
            {
                string cid = ApiClient.Str(c, "id");
                string cname = ApiClient.Str(c, "name", cid);
                string chost = ApiClient.Str(c, "host");
                string cport = ApiClient.Str(c, "port");
                string cmac = ApiClient.Str(c, "mac", "-");

                var row = new Border { Background = Theme.Panel2, BorderBrush = Theme.Border, BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(7), Padding = new Thickness(12, 8, 12, 8), Margin = new Thickness(0, 0, 0, 6) };
                var dock = new DockPanel();
                var rem = NativeUI.MakeButton(Icons.Trash, "Remove", "danger", async (s, e) =>
                {
                    await _api.Delete("/api/computers?id=" + Uri.EscapeDataString(cid));
                    await LoadDirectoryAsync();
                });
                rem.Margin = new Thickness(0);
                DockPanel.SetDock(rem, Dock.Right);
                dock.Children.Add(rem);
                dock.Children.Add(new TextBlock { Text = string.Format("{0}  —  {1}:{2}  (MAC: {3})", cname, chost, cport, cmac), FontSize = 12.5, VerticalAlignment = VerticalAlignment.Center });
                row.Child = dock;
                _dirListHost.Children.Add(row);
            }
        }

        private async Task AddComputerAsync()
        {
            string host = _compHost.Text.Trim();
            if (string.IsNullOrEmpty(host)) { ShowToast("Host/IP required"); return; }
            int port = 12100;
            int.TryParse(_compPort.Text, out port);
            await _api.PostJson("/api/computers", new Dictionary<string, object>
            {
                { "name", _compName.Text.Trim() },
                { "host", host },
                { "port", port > 0 ? port : 12100 },
                { "mac", _compMac.Text.Trim() }
            });
            ShowToast("Connecting to " + host + ":" + port + "...");
            await LoadDirectoryAsync();
        }

        private async Task ScanLanAsync()
        {
            ShowToast("Scanning LAN (UDP :12101)...");
            var d = await _api.PostJson("/api/computers/scan", new Dictionary<string, object>());
            int n = (d.ContainsKey("discovered") && d["discovered"] is ArrayList) ? ((ArrayList)d["discovered"]).Count : 0;
            ShowToast(n > 0 ? string.Format("Discovered {0} LAN PC(s)!", n) : "No LAN Student Agents responded on UDP :12101");
            await LoadDirectoryAsync();
        }

        private async Task LoadAuditAsync()
        {
            var d = await _api.GetJson("/api/security/audit");
            _auditListHost.Children.Clear();
            var controls = d.ContainsKey("controls") ? d["controls"] as ArrayList : null;
            if (controls == null) return;
            foreach (Dictionary<string, object> c in controls)
            {
                var row = new Border { Background = Theme.Panel2, BorderBrush = Theme.Border, BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(7), Padding = new Thickness(12, 9, 12, 9), Margin = new Thickness(0, 0, 0, 6) };
                var dock = new DockPanel();
                TextBlock stTxt;
                var b = NativeUI.MakeBadge(Icons.Check, ApiClient.Str(c, "status", "enforced").ToUpperInvariant(), "ok", out stTxt);
                DockPanel.SetDock(b, Dock.Right);
                dock.Children.Add(b);
                var sp = new StackPanel();
                sp.Children.Add(new TextBlock { Text = ApiClient.Str(c, "control"), FontWeight = FontWeights.Bold, FontSize = 13 });
                sp.Children.Add(new TextBlock { Text = ApiClient.Str(c, "detail"), Foreground = Theme.Muted, FontSize = 12, Margin = new Thickness(0, 2, 0, 0) });
                dock.Children.Add(sp);
                row.Child = dock;
                _auditListHost.Children.Add(row);
            }
        }

        private async Task LoadBothPrivacyAsync()
        {
            var d = await _api.GetJson("/api/both-privacy");
            if (!ApiClient.Bool(d, "agent_online", false))
            {
                _bothStatusText.Text = ApiClient.Str(d, "error", "Local Student Agent is not running yet.");
                _bothStartBtn.Visibility = Visibility.Visible;
                return;
            }
            _bothStartBtn.Visibility = Visibility.Collapsed;
            int activeM = (d.ContainsKey("active_masters") && d["active_masters"] is ArrayList) ? ((ArrayList)d["active_masters"]).Count : 0;
            _bothStatusText.Text = string.Format("Local Endpoint: {0} | Parent Key: {1} | Active Parent Masters: {2}", ApiClient.Str(d, "hostname"), ApiClient.Str(d, "key_name", "None"), activeM);
            _bothCont.IsChecked = ApiClient.Bool(d, "continuous_monitor", true);
            _bothPause.IsChecked = ApiClient.Bool(d, "monitoring_paused", false);
            _bothRemote.IsChecked = ApiClient.Bool(d, "allow_remote_control", true);
        }

        private async Task StartLocalBothAgentAsync()
        {
            ShowToast("Starting local Student Agent on port 12100...");
            var d = await _api.PostJson("/api/both-start", new Dictionary<string, object>());
            ShowToast(ApiClient.Bool(d, "ok", false) ? "Local Student Agent is now running!" : ApiClient.Str(d, "error", "Failed to start local agent"));
            await LoadBothPrivacyAsync();
        }

        private async Task SaveBothPrivacyAsync()
        {
            var d = await _api.PostJson("/api/both-privacy", new Dictionary<string, object>
            {
                { "continuous_monitor", _bothCont.IsChecked == true },
                { "monitoring_paused", _bothPause.IsChecked == true },
                { "allow_remote_control", _bothRemote.IsChecked == true }
            });
            ShowToast(ApiClient.Bool(d, "ok", false) ? "Updated Parent Master privacy preferences" : ApiClient.Str(d, "error", "Error"));
            await LoadBothPrivacyAsync();
        }

        private async Task ImportParentDocAsync()
        {
            if (string.IsNullOrEmpty(_bothDocPath) || !File.Exists(_bothDocPath)) { ShowToast("Select an .amuranauth or .veyonauth file first"); return; }
            string pw = _showBothPw ? _bothDocPwPlain.Text : _bothDocPw.Password;
            var d = await _api.PostJson("/api/both-import", new Dictionary<string, object> { { "doc", File.ReadAllText(_bothDocPath) }, { "password", pw } });
            ShowToast(ApiClient.Bool(d, "ok", false) ? "Master key authorized! This PC can now be monitored by that Master." : ApiClient.Str(d, "error", "Import error"));
            await LoadBothPrivacyAsync();
        }
    }

    public static class ConfiguratorProgram
    {
        [STAThread]
        public static void Main(string[] args)
        {
            string baseDir = BackendManager.ResolveInstallBaseDir();
            string role = BackendManager.ReadInstallRole(baseDir);
            int exitAfterMs = 0;
            for (int i = 0; i < args.Length - 1; i++)
            {
                if (args[i] == "--smoke-ms") int.TryParse(args[i + 1], out exitAfterMs);
            }

            int masterPort = BackendManager.EnsureMasterRunning(baseDir);
            var app = new Application();
            var win = new ConfiguratorWindow(baseDir, role, masterPort);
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
