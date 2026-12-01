package treeview

import (
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

type settings struct {
	paddingX, paddingY, indent, lineWidth float64
	labelSize                             float64
	labelColor, lineColor                 string
}

func readSettings(config map[string]any) settings {
	view, _ := config["treeView"].(map[string]any)
	s := settings{
		paddingX: number(view["paddingX"], 5, 0, 100), paddingY: number(view["paddingY"], 2, 0, 100),
		indent: number(view["rowIndent"], 15, 0, 400), lineWidth: number(view["lineThickness"], 1, .25, 12),
		labelColor: "fg", lineColor: "border",
	}
	theme, _ := config["themeVariables"].(map[string]any)
	viewTheme, _ := theme["treeView"].(map[string]any)
	s.labelSize = number(viewTheme["labelFontSize"], 0, 1, 256)
	if color, ok := viewTheme["labelColor"].(string); ok && scene.ValidColor(color) {
		s.labelColor = color
	}
	if color, ok := viewTheme["lineColor"].(string); ok && scene.ValidColor(color) {
		s.lineColor = color
	}
	return s
}

func number(value any, fallback, minValue, maxValue float64) float64 {
	var n float64
	switch v := value.(type) {
	case float64:
		n = v
	case int:
		n = float64(v)
	case string:
		var err error
		n, err = strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "px"), 64)
		if err != nil {
			return fallback
		}
	default:
		return fallback
	}
	if n >= minValue && n <= maxValue {
		return n
	}
	return fallback
}

type icons struct {
	show                  bool
	pack                  string
	filenames, extensions map[string]any
}

func readIcons(config map[string]any) icons {
	view, _ := config["treeView"].(map[string]any)
	show, _ := view["showIcons"].(bool)
	pack, _ := view["defaultIconPack"].(string)
	filenames, _ := view["filenameIcons"].(map[string]any)
	extensions, _ := view["extensionIcons"].(map[string]any)
	return icons{show: show, pack: pack, filenames: filenames, extensions: extensions}
}

const builtinPack = "mermaid-treeview"

func (n entry) iconWith(cfg icons) string {
	icon := n.icon
	if icon == "" && cfg.show {
		if n.directory {
			icon = "folder"
		} else {
			icon, _ = cfg.filenames[n.name].(string)
			if dot := strings.LastIndexByte(n.name, '.'); icon == "" && dot > 0 {
				ext := strings.ToLower(n.name[dot:])
				icon, _ = cfg.extensions[ext].(string)
				if icon == "" {
					icon, _ = cfg.extensions[ext[1:]].(string)
				}
			}
			if icon == "" {
				icon = "file"
			}
		}
	}
	if icon == "none" || icon == "" {
		return ""
	}
	if strings.ContainsRune(icon, ':') {
		return icon
	}
	pack := cfg.pack
	if pack == "" || icon == "file" || icon == "folder" {
		pack = builtinPack
	}
	return pack + ":" + icon
}
