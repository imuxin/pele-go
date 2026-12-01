package preset

import "github.com/imuxin/pele-go/token"

var agyLight = token.Theme{
	ID: "agy-light", Name: "Agy Light", Group: "agy", Mode: token.ModeLight,
	Colors: token.Palette{
		Background: token.MustHex("#ffffff"), Foreground: token.MustHex("#1e293b"), Muted: token.MustHex("#475569"),
		Line: token.MustHex("#64748b"), Surface: token.MustHex("#f8fafc"), SurfaceAlt: token.MustHex("#f4f4f5"),
		Border: token.MustHex("#cbd5e1"), Accent: token.MustHex("#3279f9"), Critical: token.MustHex("#e11d48"),
		Series: [8]token.Color{
			token.MustHex("#3279f9"), token.MustHex("#0ea5e9"), token.MustHex("#10b981"), token.MustHex("#f59e0b"),
			token.MustHex("#8b5cf6"), token.MustHex("#ec4899"), token.MustHex("#14b8a6"), token.MustHex("#64748b"),
		},
	},
	Controls: token.ControlColors{
		SurfaceHover: token.MustHex("#f1f5f9"), SurfacePressed: token.MustHex("#e2e8f0"),
		AccentHover: token.MustHex("#2563eb"), AccentPressed: token.MustHex("#1d4ed8"), AccentText: token.MustHex("#ffffff"),
		Selection: token.RGBA(50, 121, 249, .18), Warning: token.MustHex("#d97706"), Success: token.MustHex("#059669"),
	},
	FocusRing: token.FocusRing{Color: token.OKLCHA(.60, .20, 260, .92), InvalidColor: token.MustHex("#e11d48"), Width: 2, Offset: 1},
	Metrics:   token.Metrics{Radius: 2, Spacing: 4, FontSize: 14},
	Diagram:   token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeOrthogonal, ClusterStyle: token.ClusterHeader},
}

var agyDark = token.Theme{
	ID: "agy-dark", Name: "Agy Dark", Group: "agy", Mode: token.ModeDark,
	Colors: token.Palette{
		Background: token.MustHex("#0f172a"), Foreground: token.MustHex("#f1f5f9"), Muted: token.MustHex("#94a3b8"),
		Line: token.MustHex("#94a3b8"), Surface: token.MustHex("#1e293b"), SurfaceAlt: token.MustHex("#27272a"),
		Border: token.MustHex("#475569"), Accent: token.MustHex("#60a5fa"), Critical: token.MustHex("#fb7185"),
		Series: [8]token.Color{
			token.MustHex("#60a5fa"), token.MustHex("#38bdf8"), token.MustHex("#34d399"), token.MustHex("#fbbf24"),
			token.MustHex("#a78bfa"), token.MustHex("#f472b6"), token.MustHex("#2dd4bf"), token.MustHex("#94a3b8"),
		},
	},
	Controls: token.ControlColors{
		SurfaceHover: token.MustHex("#293548"), SurfacePressed: token.MustHex("#334155"),
		AccentHover: token.MustHex("#93c5fd"), AccentPressed: token.MustHex("#3b82f6"), AccentText: token.MustHex("#0f172a"),
		Selection: token.RGBA(96, 165, 250, .32), Warning: token.MustHex("#fbbf24"), Success: token.MustHex("#34d399"),
	},
	FocusRing: token.FocusRing{Color: token.OKLCHA(.76, .15, 255, .92), InvalidColor: token.MustHex("#fb7185"), Width: 2, Offset: 1},
	Metrics:   token.Metrics{Radius: 2, Spacing: 4, FontSize: 14},
	Diagram:   token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeOrthogonal, ClusterStyle: token.ClusterHeader},
}

// AgyLight returns the read-only Agy light preset. Clone it before customization.
func AgyLight() *token.Theme { return &agyLight }

// AgyDark returns the read-only Agy dark preset. Clone it before customization.
func AgyDark() *token.Theme { return &agyDark }
