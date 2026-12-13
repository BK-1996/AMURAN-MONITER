using System;
using System.Collections;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Net.Http;
using System.Net.Sockets;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Media.Imaging;

namespace AmuranDesktop
{
    public static class Theme
    {
        public static readonly SolidColorBrush Bg = BrushFrom("#050807");
        public static readonly SolidColorBrush Panel = BrushFrom("#0B110E");
        public static readonly SolidColorBrush Panel2 = BrushFrom("#101915");
        public static readonly SolidColorBrush Border = BrushFrom("#1B2B23");
        public static readonly SolidColorBrush BorderHi = BrushFrom("#264234");
        public static readonly SolidColorBrush Text = BrushFrom("#ECFDF5");
        public static readonly SolidColorBrush Muted = BrushFrom("#7F9F8E");
        public static readonly SolidColorBrush Accent = BrushFrom("#10B981");
        public static readonly SolidColorBrush AccentHi = BrushFrom("#22C55E");
        public static readonly SolidColorBrush AccentDim = BrushFrom("#1F10B981");
        public static readonly SolidColorBrush AccentDarkText = BrushFrom("#04120C");
        public static readonly SolidColorBrush Danger = BrushFrom("#EF4444");
        public static readonly SolidColorBrush DangerBg = BrushFrom("#281214");
        public static readonly SolidColorBrush DangerBorder = BrushFrom("#6B2428");
        public static readonly SolidColorBrush DangerText = BrushFrom("#FCA5A5");
        public static readonly SolidColorBrush WarnBg = BrushFrom("#291E0B");
        public static readonly SolidColorBrush WarnBorder = BrushFrom("#784E10");
        public static readonly SolidColorBrush WarnText = BrushFrom("#FBBF24");
        public static readonly SolidColorBrush InputBg = BrushFrom("#060A08");

        public static SolidColorBrush BrushFrom(string hex)
        {
            var c = (System.Windows.Media.Color)System.Windows.Media.ColorConverter.ConvertFromString(hex);
            var b = new SolidColorBrush(c);
            b.Freeze();
            return b;
        }
    }

    public static class Icons
    {
        public const string Monitor = "M2 4 C2 3 3 2 4 2 L20 2 C21 2 22 3 22 4 L22 15 C22 16 21 17 20 17 L4 17 C3 17 2 16 2 15 Z M8 21 L16 21 M12 17 L12 21 M12 7.5 A2 2 0 1 0 12 11.5 A2 2 0 1 0 12 7.5";
        public const string Gear = "M12 9 A3 3 0 1 0 12 15 A3 3 0 1 0 12 9 M19.4 15 L21 14 L21 10 L19.4 9 L18 6.5 L19 5 L16 2.5 L14.5 3.8 L12 3 L9.5 3.8 L8 2.5 L5 5 L6 6.5 L4.6 9 L3 10 L3 14 L4.6 15 L6 17.5 L5 19 L8 21.5 L9.5 20.2 L12 21 L14.5 20.2 L16 21.5 L19 19 L18 17.5 Z";
        public const string Key = "M21 2 L19 4 M15.5 7.5 L21 2 M19 4 L22 7 L19 10 M7.5 11 A5.5 5.5 0 1 0 13 16.5 A5.5 5.5 0 1 0 7.5 11 M11.4 12.6 L15.5 7.5";
        public const string Relay = "M12 10 A2 2 0 1 0 12 14 A2 2 0 1 0 12 10 M16.2 7.8 A6 6 0 0 1 16.2 16.2 M7.8 16.2 A6 6 0 0 1 7.8 7.8 M19 5 A10 10 0 0 1 19 19 M5 19 A10 10 0 0 1 5 5";
        public const string Lock = "M5 11 L19 11 C20 11 21 12 21 13 L21 20 C21 21 20 22 19 22 L5 22 C4 22 3 21 3 20 L3 13 C3 12 4 11 5 11 Z M7 11 L7 7 A5 5 0 0 1 17 7 L17 11";
        public const string Unlock = "M5 11 L19 11 C20 11 21 12 21 13 L21 20 C21 21 20 22 19 22 L5 22 C4 22 3 21 3 20 L3 13 C3 12 4 11 5 11 Z M7 11 L7 7 A5 5 0 0 1 16.8 5.5";
        public const string CheckSquare = "M9 11 L12 14 L22 4 M21 12 L21 19 C21 20 20 21 19 21 L5 21 C4 21 3 20 3 19 L3 5 C3 4 4 3 5 3 L16 3";
        public const string ClearSquare = "M4 3 L20 3 C20.6 3 21 3.4 21 4 L21 20 C21 20.6 20.6 21 20 21 L4 21 C3.4 21 3 20.6 3 20 L3 4 C3 3.4 3.4 3 4 3 Z M9 9 L15 15 M15 9 L9 15";
        public const string Eye = "M1 12 C4 7 8 4 12 4 C16 4 20 7 23 12 C20 17 16 20 12 20 C8 20 4 17 1 12 Z M12 9 A3 3 0 1 0 12 15 A3 3 0 1 0 12 9";
        public const string Cursor = "M3 3 L10 20 L12.6 12.6 L20 10 Z";
        public const string Play = "M5 3 L19 12 L5 21 Z";
        public const string StopBox = "M5 5 L19 5 L19 19 L5 19 Z";
        public const string Message = "M21 15 C21 16 20 17 19 17 L7 17 L3 21 L3 5 C3 4 4 3 5 3 L19 3 C20 3 21 4 21 5 Z";
        public const string Terminal = "M4 17 L10 11 L4 5 M12 19 L20 19";
        public const string External = "M18 13 L18 19 C18 20 17 21 16 21 L5 21 C4 21 3 20 3 19 L3 8 C3 7 4 6 5 6 L11 6 M15 3 L21 3 L21 9 M10 14 L21 3";
        public const string Upload = "M21 15 L21 19 C21 20 20 21 19 21 L5 21 C4 21 3 20 3 19 L3 15 M17 8 L12 3 L7 8 M12 3 L12 15";
        public const string Download = "M21 15 L21 19 C21 20 20 21 19 21 L5 21 C4 21 3 20 3 19 L3 15 M7 10 L12 15 L17 10 M12 15 L12 3";
        public const string Camera = "M23 19 C23 20 22 21 21 21 L3 21 C2 21 1 20 1 19 L1 8 C1 7 2 6 3 6 L7 6 L9 3 L15 3 L17 6 L21 6 C22 6 23 7 23 8 Z M12 9.5 A3.5 3.5 0 1 0 12 16.5 A3.5 3.5 0 1 0 12 9.5";
        public const string Zap = "M13 2 L3 14 L12 14 L11 22 L21 10 L12 10 Z";
        public const string LogOut = "M9 21 L5 21 C4 21 3 20 3 19 L3 5 C3 4 4 3 5 3 L9 3 M16 17 L21 12 L16 7 M21 12 L9 12";
        public const string Refresh = "M23 4 L23 10 L17 10 M20.5 15 A9 9 0 1 1 18.4 5.6 L23 10";
        public const string Power = "M18.4 6.6 A9 9 0 1 1 5.6 6.6 M12 2 L12 12";
        public const string Globe = "M12 2 A10 10 0 1 0 12 22 A10 10 0 1 0 12 2 M2 12 L22 12 M12 2 C15 6 15 18 12 22 M12 2 C9 6 9 18 12 22";
        public const string Wifi = "M5 12.6 A11 11 0 0 1 19 12.6 M1.4 9 A16 16 0 0 1 22.6 9 M8.5 16.1 A6 6 0 0 1 15.5 16.1 M12 20 L12.01 20";
        public const string StopOct = "M7.9 2 L16.1 2 L22 7.9 L22 16.1 L16.1 22 L7.9 22 L2 16.1 L2 7.9 Z M9 9 L15 9 L15 15 L9 15 Z";
        public const string Shield = "M12 22 C12 22 20 18 20 12 L20 5 L12 2 L4 5 L4 12 C4 18 12 22 12 22 Z M9 12 L11 14 L15 10";
        public const string Users = "M17 21 L17 19 C17 16.8 15.2 15 13 15 L5 15 C2.8 15 1 16.8 1 19 L1 21 M9 3 A4 4 0 1 0 9 11 A4 4 0 1 0 9 3 M23 21 L23 19 C23 17.5 21.8 16 20 15.5 M16 3.5 A4 4 0 0 1 16 10.5";
        public const string Info = "M12 2 A10 10 0 1 0 12 22 A10 10 0 1 0 12 2 M12 16 L12 12 M12 8 L12.01 8";
        public const string Save = "M19 21 L5 21 C4 21 3 20 3 19 L3 5 C3 4 4 3 5 3 L16 3 L21 8 L21 19 C21 20 20 21 19 21 Z M17 21 L17 13 L7 13 L7 21 M7 3 L7 8 L15 8";
        public const string Copy = "M9 9 L20 9 C21 9 22 10 22 11 L22 20 C22 21 21 22 20 22 L11 22 C10 22 9 21 9 20 Z M5 15 L4 15 C3 15 2 14 2 13 L2 4 C2 3 3 2 4 2 L13 2 C14 2 15 3 15 4 L15 5";
        public const string Plus = "M12 5 L12 19 M5 12 L19 12";
        public const string Check = "M20 6 L9 17 L4 12";
        public const string Trash = "M3 6 L21 6 M8 6 L8 4 L16 4 L16 6 M19 6 L18 20 C18 21 17 22 16 22 L8 22 C7 22 6 21 6 20 L5 6";
        public const string Close = "M18 6 L6 18 M6 6 L18 18";
        public const string Scan = "M12 2 A10 10 0 1 1 2 12 M2 12 L6 12 L9 6 L13 18 L16 12 L22 12";
        public const string Cloud = "M18 10 L16.7 10 A7.5 7.5 0 1 0 9 20 L18 20 A4.5 4.5 0 0 0 18 10 Z";
        public const string Mesh = "M2 2 L10 2 L10 10 L2 10 Z M14 2 L22 2 L22 10 L14 10 Z M8 14 L16 14 L16 22 L8 22 Z M6 10 L6 12 L18 12 L18 10 M12 12 L12 14";
        public const string FileDoc = "M14 2 L6 2 C4.9 2 4 2.9 4 4 L4 20 C4 21.1 4.9 22 6 22 L18 22 C19.1 22 20 21.1 20 20 L20 8 Z M14 2 L14 8 L20 8 M12 18 L12 12 M9 15 L15 15";
        public const string Folder = "M22 19 C22 20.1 21.1 21 20 21 L4 21 C2.9 21 2 20.1 2 19 L2 5 C2 3.9 2.9 3 4 3 L9 3 L11 6 L20 6 C21.1 6 22 6.9 22 8 Z";
        public const string Pause = "M6 4 L10 4 L10 20 L6 20 Z M14 4 L18 4 L18 20 L14 20 Z";
        public const string Keyboard = "M2 6 L22 6 L22 18 L2 18 Z M6 10 L6.1 10 M10 10 L10.1 10 M14 10 L14.1 10 M18 10 L18.1 10 M8 14 L16 14";

        public static UIElement Path(string data, System.Windows.Media.Brush stroke, double size = 14)
        {
            var p = new System.Windows.Shapes.Path();
            p.Data = Geometry.Parse(data);
            p.Stroke = stroke;
            p.StrokeThickness = 1.8;
            p.StrokeStartLineCap = PenLineCap.Round;
            p.StrokeEndLineCap = PenLineCap.Round;
            p.StrokeLineJoin = PenLineJoin.Round;
            p.Stretch = Stretch.Uniform;
            p.Width = size;
            p.Height = size;
            p.SnapsToDevicePixels = false;
            return p;
        }
    }

    public static class NativeUI
    {
        [DllImport("dwmapi.dll")]
        private static extern int DwmSetWindowAttribute(IntPtr hwnd, int attr, ref int attrValue, int attrSize);

        public static void ApplyDarkTitleBar(Window w)
        {
            w.SourceInitialized += (s, e) =>
            {
                try
                {
                    IntPtr hwnd = new WindowInteropHelper(w).Handle;
                    int val = 1;
                    if (DwmSetWindowAttribute(hwnd, 20, ref val, 4) != 0)
                    {
                        DwmSetWindowAttribute(hwnd, 19, ref val, 4);
                    }
                }
                catch { }
            };
        }

        public static void ApplyWindowIcon(Window w, string icoPath)
        {
            try
            {
                if (File.Exists(icoPath))
                {
                    w.Icon = BitmapFrame.Create(new Uri(icoPath, UriKind.Absolute));
                }
            }
            catch { }
        }

        public static BitmapImage LoadPng(string path)
        {
            try
            {
                if (!File.Exists(path)) return null;
                var bmp = new BitmapImage();
                bmp.BeginInit();
                bmp.UriSource = new Uri(path, UriKind.Absolute);
                bmp.CacheOption = BitmapCacheOption.OnLoad;
                bmp.EndInit();
                bmp.Freeze();
                return bmp;
            }
            catch { return null; }
        }

        public static BitmapImage DecodeJpegBytes(byte[] bytes)
        {
            if (bytes == null || bytes.Length == 0) return null;
            using (var ms = new MemoryStream(bytes))
            {
                var bmp = new BitmapImage();
                bmp.BeginInit();
                bmp.StreamSource = ms;
                bmp.CacheOption = BitmapCacheOption.OnLoad;
                bmp.EndInit();
                bmp.Freeze();
                return bmp;
            }
        }

        public static Button MakeButton(string iconData, string text, string kind, RoutedEventHandler onClick, string tooltip = null)
        {
            var btn = new Button();
            btn.Cursor = Cursors.Hand;
            btn.Margin = new Thickness(0, 0, 6, 4);
            btn.Padding = new Thickness(10, 6, 10, 6);
            btn.FontSize = 12;
            btn.FontWeight = FontWeights.SemiBold;
            btn.BorderThickness = new Thickness(1);
            if (!string.IsNullOrEmpty(tooltip)) btn.ToolTip = tooltip;

            SolidColorBrush bg = Theme.Panel2;
            SolidColorBrush bd = Theme.Border;
            SolidColorBrush fg = Theme.Text;
            SolidColorBrush hoverBg = Theme.BrushFrom("#16261E");
            SolidColorBrush hoverBd = Theme.BorderHi;

            if (kind == "primary")
            {
                bg = Theme.Accent;
                bd = Theme.Accent;
                fg = Theme.AccentDarkText;
                hoverBg = Theme.AccentHi;
                hoverBd = Theme.AccentHi;
            }
            else if (kind == "danger")
            {
                bg = Theme.DangerBg;
                bd = Theme.DangerBorder;
                fg = Theme.DangerText;
                hoverBg = Theme.BrushFrom("#3B181B");
                hoverBd = Theme.Danger;
            }

            btn.Background = bg;
            btn.BorderBrush = bd;
            btn.Foreground = fg;

            var tpl = new ControlTemplate(typeof(Button));
            var borderFactory = new FrameworkElementFactory(typeof(Border), "bd");
            borderFactory.SetValue(Border.BackgroundProperty, new TemplateBindingExtension(Button.BackgroundProperty));
            borderFactory.SetValue(Border.BorderBrushProperty, new TemplateBindingExtension(Button.BorderBrushProperty));
            borderFactory.SetValue(Border.BorderThicknessProperty, new TemplateBindingExtension(Button.BorderThicknessProperty));
            borderFactory.SetValue(Border.CornerRadiusProperty, new CornerRadius(6));
            borderFactory.SetValue(Border.PaddingProperty, new TemplateBindingExtension(Button.PaddingProperty));
            var cp = new FrameworkElementFactory(typeof(ContentPresenter));
            cp.SetValue(ContentPresenter.HorizontalAlignmentProperty, HorizontalAlignment.Center);
            cp.SetValue(ContentPresenter.VerticalAlignmentProperty, VerticalAlignment.Center);
            borderFactory.AppendChild(cp);
            tpl.VisualTree = borderFactory;

            var hoverTrigger = new Trigger { Property = UIElement.IsMouseOverProperty, Value = true };
            hoverTrigger.Setters.Add(new Setter(Border.BackgroundProperty, hoverBg, "bd"));
            hoverTrigger.Setters.Add(new Setter(Border.BorderBrushProperty, hoverBd, "bd"));
            tpl.Triggers.Add(hoverTrigger);

            var pressTrigger = new Trigger { Property = ButtonBase.IsPressedProperty, Value = true };
            pressTrigger.Setters.Add(new Setter(UIElement.OpacityProperty, 0.85, "bd"));
            tpl.Triggers.Add(pressTrigger);

            btn.Template = tpl;
            SetButtonContent(btn, iconData, text, fg);
            if (onClick != null) btn.Click += onClick;
            return btn;
        }

        public static void SetButtonContent(Button btn, string iconData, string text, System.Windows.Media.Brush stroke)
        {
            var sp = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            if (!string.IsNullOrEmpty(iconData))
            {
                var ic = Icons.Path(iconData, stroke, 13.5);
                if (!string.IsNullOrEmpty(text))
                {
                    ((FrameworkElement)ic).Margin = new Thickness(0, 0, 6, 0);
                }
                sp.Children.Add(ic);
            }
            if (!string.IsNullOrEmpty(text))
            {
                sp.Children.Add(new TextBlock { Text = text, VerticalAlignment = VerticalAlignment.Center });
            }
            btn.Content = sp;
        }

        public static Border MakeBadge(string iconData, string text, string state, out TextBlock labelOut)
        {
            SolidColorBrush bg = Theme.Panel2;
            SolidColorBrush bd = Theme.Border;
            SolidColorBrush fg = Theme.Muted;
            if (state == "ok")
            {
                bg = Theme.BrushFrom("#0E261C");
                bd = Theme.BrushFrom("#1F5C41");
                fg = Theme.BrushFrom("#34D399");
            }
            else if (state == "warn")
            {
                bg = Theme.WarnBg;
                bd = Theme.WarnBorder;
                fg = Theme.WarnText;
            }
            var wrap = new Border
            {
                Background = bg,
                BorderBrush = bd,
                BorderThickness = new Thickness(1),
                CornerRadius = new CornerRadius(6),
                Padding = new Thickness(10, 4, 10, 4),
                Margin = new Thickness(0, 0, 6, 0),
                VerticalAlignment = VerticalAlignment.Center
            };
            var sp = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            if (!string.IsNullOrEmpty(iconData))
            {
                var ic = (FrameworkElement)Icons.Path(iconData, fg, 12);
                ic.Margin = new Thickness(0, 0, 6, 0);
                sp.Children.Add(ic);
            }
            labelOut = new TextBlock { Text = text, Foreground = fg, FontSize = 11, FontWeight = FontWeights.SemiBold, VerticalAlignment = VerticalAlignment.Center };
            sp.Children.Add(labelOut);
            wrap.Child = sp;
            return wrap;
        }

        public static void UpdateBadge(Border wrap, string text, string state)
        {
            if (wrap == null) return;
            SolidColorBrush bg = Theme.Panel2;
            SolidColorBrush bd = Theme.Border;
            SolidColorBrush fg = Theme.Muted;
            if (state == "ok")
            {
                bg = Theme.BrushFrom("#0E261C");
                bd = Theme.BrushFrom("#1F5C41");
                fg = Theme.BrushFrom("#34D399");
            }
            else if (state == "warn")
            {
                bg = Theme.WarnBg;
                bd = Theme.WarnBorder;
                fg = Theme.WarnText;
            }
            wrap.Background = bg;
            wrap.BorderBrush = bd;
            var sp = wrap.Child as StackPanel;
            if (sp == null) return;
            foreach (var ch in sp.Children)
            {
                var p = ch as System.Windows.Shapes.Path;
                if (p != null) p.Stroke = fg;
                var tb = ch as TextBlock;
                if (tb != null)
                {
                    tb.Text = text;
                    tb.Foreground = fg;
                }
            }
        }

        public static void StyleInput(Control ctrl, double minWidth = 180)
        {
            ctrl.Background = Theme.InputBg;
            ctrl.Foreground = Theme.Text;
            ctrl.BorderBrush = Theme.Border;
            ctrl.BorderThickness = new Thickness(1);
            ctrl.Padding = new Thickness(9, 6, 9, 6);
            ctrl.FontSize = 12.5;
            ctrl.MinWidth = minWidth;
        }

        public static TextBox MakeTextBox(string placeholderHint = "", double minWidth = 200)
        {
            var tb = new TextBox();
            StyleInput(tb, minWidth);
            tb.CaretBrush = Theme.Accent;
            if (!string.IsNullOrEmpty(placeholderHint)) tb.ToolTip = placeholderHint;
            return tb;
        }

        public static CheckBox MakeCheckBox(string text, bool isChecked = true)
        {
            var cb = new CheckBox
            {
                Content = text,
                IsChecked = isChecked,
                Foreground = Theme.Text,
                FontSize = 13,
                Margin = new Thickness(0, 6, 0, 6),
                Cursor = Cursors.Hand
            };
            return cb;
        }

        public static Border MakePanelCard(string title, string iconData, StackPanel innerOut)
        {
            var card = new Border
            {
                Background = Theme.Panel,
                BorderBrush = Theme.Border,
                BorderThickness = new Thickness(1),
                CornerRadius = new CornerRadius(10),
                Padding = new Thickness(18),
                Margin = new Thickness(0, 0, 0, 14)
            };
            var hdr = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 0, 0, 10) };
            if (!string.IsNullOrEmpty(iconData))
            {
                var ic = (FrameworkElement)Icons.Path(iconData, Theme.Accent, 16);
                ic.Margin = new Thickness(0, 0, 8, 0);
                hdr.Children.Add(ic);
            }
            hdr.Children.Add(new TextBlock
            {
                Text = title,
                Foreground = Theme.BrushFrom("#D1FAE5"),
                FontSize = 14,
                FontWeight = FontWeights.Bold,
                VerticalAlignment = VerticalAlignment.Center
            });
            innerOut.Children.Insert(0, hdr);
            card.Child = innerOut;
            return card;
        }

        public static string ShowPromptDialog(Window owner, string title, string message, string defaultVal = "", bool allowEmpty = false)
        {
            string result = null;
            var dlg = new Window
            {
                Title = title,
                Width = 490,
                SizeToContent = SizeToContent.Height,
                WindowStartupLocation = owner != null ? WindowStartupLocation.CenterOwner : WindowStartupLocation.CenterScreen,
                Owner = owner,
                Background = Theme.Bg,
                Foreground = Theme.Text,
                ResizeMode = ResizeMode.NoResize,
                ShowInTaskbar = false
            };
            ApplyDarkTitleBar(dlg);
            if (owner != null) dlg.Icon = owner.Icon;

            var root = new StackPanel { Margin = new Thickness(22) };
            root.Children.Add(new TextBlock { Text = message, Foreground = Theme.Muted, FontSize = 13, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 0, 0, 12) });
            var tb = MakeTextBox("", 420);
            tb.Text = defaultVal ?? "";
            root.Children.Add(tb);

            var btns = new StackPanel { Orientation = Orientation.Horizontal, HorizontalAlignment = HorizontalAlignment.Right, Margin = new Thickness(0, 18, 0, 2) };
            btns.Children.Add(MakeButton(Icons.Close, "Cancel", "normal", (s, e) => { dlg.DialogResult = false; dlg.Close(); }));
            btns.Children.Add(MakeButton(Icons.Check, "Send", "primary", (s, e) =>
            {
                if (!allowEmpty && string.IsNullOrWhiteSpace(tb.Text)) return;
                result = tb.Text;
                dlg.DialogResult = true;
                dlg.Close();
            }));
            root.Children.Add(btns);
            dlg.Content = root;
            dlg.Loaded += (s, e) => { tb.Focus(); tb.SelectAll(); };
            dlg.KeyDown += (s, e) =>
            {
                if (e.Key == Key.Enter) { if (allowEmpty || !string.IsNullOrWhiteSpace(tb.Text)) { result = tb.Text; dlg.DialogResult = true; dlg.Close(); } }
                if (e.Key == Key.Escape) { dlg.DialogResult = false; dlg.Close(); }
            };
            dlg.ShowDialog();
            return result;
        }

        public static bool ShowConfirmDialog(Window owner, string title, string message, string okLabel = "Confirm", bool danger = false, string cancelLabel = "Cancel")
        {
            bool confirmed = false;
            var dlg = new Window
            {
                Title = title,
                Width = 520,
                SizeToContent = SizeToContent.Height,
                WindowStartupLocation = owner != null ? WindowStartupLocation.CenterOwner : WindowStartupLocation.CenterScreen,
                Owner = owner,
                Background = Theme.Bg,
                Foreground = Theme.Text,
                ResizeMode = ResizeMode.NoResize,
                ShowInTaskbar = false
            };
            ApplyDarkTitleBar(dlg);
            if (owner != null) dlg.Icon = owner.Icon;

            var root = new StackPanel { Margin = new Thickness(22) };
            var hdr = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 0, 0, 12) };
            var ic = (FrameworkElement)Icons.Path(Icons.Shield, danger ? Theme.Danger : Theme.Accent, 20);
            ic.Margin = new Thickness(0, 0, 10, 0);
            hdr.Children.Add(ic);
            hdr.Children.Add(new TextBlock { Text = title, FontSize = 15, FontWeight = FontWeights.Bold, Foreground = danger ? Theme.DangerText : Theme.Text, VerticalAlignment = VerticalAlignment.Center });
            root.Children.Add(hdr);

            root.Children.Add(new TextBlock { Text = message, Foreground = Theme.Text, FontSize = 13, LineHeight = 20, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 0, 0, 18) });

            var btns = new StackPanel { Orientation = Orientation.Horizontal, HorizontalAlignment = HorizontalAlignment.Right, Margin = new Thickness(0, 4, 0, 2) };
            btns.Children.Add(MakeButton(Icons.Close, cancelLabel, danger ? "normal" : "danger", (s, e) => { dlg.DialogResult = false; dlg.Close(); }));
            btns.Children.Add(MakeButton(Icons.Check, okLabel, danger ? "danger" : "primary", (s, e) => { confirmed = true; dlg.DialogResult = true; dlg.Close(); }));
            root.Children.Add(btns);
            dlg.Content = root;
            dlg.KeyDown += (s, e) => { if (e.Key == Key.Escape) { dlg.Close(); } };
            dlg.ShowDialog();
            return confirmed;
        }

        public static void OpenExternalUrl(string url)
        {
            if (string.IsNullOrWhiteSpace(url)) return;
            if (!url.StartsWith("http://", StringComparison.OrdinalIgnoreCase) &&
                !url.StartsWith("https://", StringComparison.OrdinalIgnoreCase))
            {
                return;
            }
            try
            {
                Process.Start(new ProcessStartInfo(url) { UseShellExecute = true });
            }
            catch { }
        }
    }

    public static class BackendManager
    {
        public static readonly JavaScriptSerializer Json = CreateSerializer();

        private static JavaScriptSerializer CreateSerializer()
        {
            var s = new JavaScriptSerializer();
            s.MaxJsonLength = 64 * 1024 * 1024;
            return s;
        }

        public static string ResolveInstallBaseDir()
        {
            string exeDir = Path.GetDirectoryName(Process.GetCurrentProcess().MainModule.FileName);
            if (Directory.Exists(Path.Combine(exeDir, "bin"))) return exeDir;
            // Fallback for dev/testing
            string parentDist = Path.GetFullPath(Path.Combine(exeDir, ".."));
            if (Directory.Exists(Path.Combine(parentDist, "bin"))) return parentDist;
            return exeDir;
        }

        public static string ReadInstallRole(string baseDir)
        {
            try
            {
                string p = Path.Combine(baseDir, "config", "install-role.json");
                if (File.Exists(p))
                {
                    var obj = Json.Deserialize<Dictionary<string, object>>(File.ReadAllText(p));
                    if (obj != null && obj.ContainsKey("role"))
                    {
                        string r = Convert.ToString(obj["role"]);
                        if (r == "student" || r == "master" || r == "both") return r;
                    }
                }
            }
            catch { }
            return "master";
        }

        private static bool IsPortOpen(int port)
        {
            try
            {
                using (var tcp = new TcpClient())
                {
                    var ar = tcp.BeginConnect("127.0.0.1", port, null, null);
                    if (!ar.AsyncWaitHandle.WaitOne(220)) return false;
                    tcp.EndConnect(ar);
                    return true;
                }
            }
            catch { return false; }
        }

        private static bool CheckProduct(string url, string expectedProduct)
        {
            try
            {
                using (var cl = new HttpClient { Timeout = TimeSpan.FromMilliseconds(450) })
                {
                    string body = cl.GetStringAsync(url).Result;
                    var map = Json.Deserialize<Dictionary<string, object>>(body);
                    return map != null && map.ContainsKey("product") && Convert.ToString(map["product"]) == expectedProduct;
                }
            }
            catch { return false; }
        }

        private static int FindServicePort(int preferred, string endpoint, string expectedProduct, out bool alreadyRunning)
        {
            if (!IsPortOpen(preferred)) { alreadyRunning = false; return preferred; }
            if (CheckProduct("http://127.0.0.1:" + preferred + endpoint, expectedProduct))
            {
                alreadyRunning = true;
                return preferred;
            }
            for (int p = preferred + 10; p < preferred + 30; p++)
            {
                if (!IsPortOpen(p)) { alreadyRunning = false; return p; }
                if (CheckProduct("http://127.0.0.1:" + p + endpoint, expectedProduct))
                {
                    alreadyRunning = true;
                    return p;
                }
            }
            alreadyRunning = false;
            return preferred;
        }

        public static void StartHidden(string exe, string args)
        {
            var psi = new ProcessStartInfo
            {
                FileName = exe,
                Arguments = args,
                UseShellExecute = false,
                CreateNoWindow = true,
                WindowStyle = ProcessWindowStyle.Hidden
            };
            Process.Start(psi);
        }

        public static int EnsureMasterRunning(string baseDir)
        {
            string binDir = Path.Combine(baseDir, "bin");
            string uiDir = Path.Combine(baseDir, "ui");
            bool masterRunning;
            int masterPort = FindServicePort(8080, "/api/status", "AMURAN Monitor", out masterRunning);
            if (!masterRunning)
            {
                bool relayRunning;
                int relayPort = FindServicePort(8443, "/health", "AMURAN Monitor Relay", out relayRunning);
                if (!relayRunning)
                {
                    string relayExe = Path.Combine(binDir, "amuran-relay.exe");
                    if (File.Exists(relayExe)) StartHidden(relayExe, "-listen :" + relayPort);
                }
                string masterExe = Path.Combine(binDir, "amuran-master.exe");
                if (File.Exists(masterExe))
                {
                    StartHidden(masterExe, "-listen :" + masterPort + " -ui-dir \"" + uiDir + "\"");
                    for (int i = 0; i < 30; i++)
                    {
                        if (CheckProduct("http://127.0.0.1:" + masterPort + "/api/status", "AMURAN Monitor")) break;
                        System.Threading.Thread.Sleep(150);
                    }
                }
            }

            // If Both role, ensure local Student Agent is also running (clear prior MasterStopped if launched from desktop UI)
            if (ReadInstallRole(baseDir) == "both" && !IsPortOpen(12100))
            {
                string agentExe = Path.Combine(binDir, "amuran-agent.exe");
                if (File.Exists(agentExe))
                {
                    StartHidden(agentExe, "--background --resume --no-prompt --role both");
                    for (int i = 0; i < 20; i++)
                    {
                        if (IsPortOpen(12100)) break;
                        System.Threading.Thread.Sleep(150);
                    }
                }
            }
            return masterPort;
        }

        public static int EnsureAgentRunning(string baseDir)
        {
            string agentExe = Path.Combine(baseDir, "bin", "amuran-agent.exe");
            if (!IsPortOpen(12100) && File.Exists(agentExe))
            {
                StartHidden(agentExe, "--background --resume --no-prompt --role student");
                for (int i = 0; i < 30; i++)
                {
                    if (IsPortOpen(12100)) break;
                    System.Threading.Thread.Sleep(150);
                }
            }
            return 12100;
        }
    }

    public class ApiClient
    {
        private readonly string _baseUrl;
        private readonly HttpClient _http;

        public ApiClient(string baseUrl)
        {
            _baseUrl = baseUrl.TrimEnd('/');
            _http = new HttpClient { Timeout = TimeSpan.FromSeconds(120) };
        }

        public string BaseUrl { get { return _baseUrl; } }

        public async Task<Dictionary<string, object>> GetJson(string path)
        {
            string s = await _http.GetStringAsync(_baseUrl + path);
            return BackendManager.Json.Deserialize<Dictionary<string, object>>(s) ?? new Dictionary<string, object>();
        }

        public async Task<Dictionary<string, object>> PostJson(string path, object payload)
        {
            string json = BackendManager.Json.Serialize(payload ?? new Dictionary<string, object>());
            var res = await _http.PostAsync(_baseUrl + path, new StringContent(json, Encoding.UTF8, "application/json"));
            string s = await res.Content.ReadAsStringAsync();
            return BackendManager.Json.Deserialize<Dictionary<string, object>>(s) ?? new Dictionary<string, object>();
        }

        public async Task<byte[]> GetBytes(string path)
        {
            return await _http.GetByteArrayAsync(_baseUrl + path);
        }

        public async Task Delete(string path)
        {
            await _http.DeleteAsync(_baseUrl + path);
        }

        public static string Str(Dictionary<string, object> d, string k, string fallback = "")
        {
            object v;
            if (d != null && d.TryGetValue(k, out v) && v != null) return Convert.ToString(v);
            return fallback;
        }

        public static bool Bool(Dictionary<string, object> d, string k, bool fallback = false)
        {
            object v;
            if (d != null && d.TryGetValue(k, out v) && v != null)
            {
                try { return Convert.ToBoolean(v); } catch { }
            }
            return fallback;
        }

        public static int Int(Dictionary<string, object> d, string k, int fallback = 0)
        {
            object v;
            if (d != null && d.TryGetValue(k, out v) && v != null)
            {
                try { return Convert.ToInt32(v); } catch { }
            }
            return fallback;
        }
    }
}
