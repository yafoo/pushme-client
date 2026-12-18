package ui

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	rand "math/rand/v2"

	"PushMe/internal/core"
	db "PushMe/internal/models"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/egoist/mygo/ui/markdown"
)

var detailMarkdown = markdown.Options{
	PreserveLineBreaks: true,
	LoadImage:          loadMarkdownImage,
}

var noteMarkdown = markdown.Options{
	PreserveLineBreaks: true,
	LoadImage:          loadMarkdownImage,
	Theme:              &markdown.Theme{Text: noteInk, Strong: noteInk, Muted: s.Hex("#8D6E63"), Link: s.Hex("#6D4C41")},
}

type messagePage struct {
	app        *App
	id         uint
	win        *mygo.Window
	msg        *ui.Signal[*db.Msg]
	rich       *ui.Signal[*mygo.WebView]
	web        *mygo.WebView
	confirm    *ui.Signal[bool]
	pageHover  *ui.Signal[bool]
	toolsHover *ui.Signal[bool]
}

// needsWebView picks the native renderer whenever the message does not need
// browser features. SVG is native when MyGo can draw the document in full;
// unsupported SVGs fall back to the same sandboxed renderer as ECharts/HTML.
func needsWebView(m *db.Msg) bool {
	if m.Type == "svg" {
		_, native := nativeSVG(m.Content)
		return !native
	}
	return isRichType(m.Type)
}

func newMessagePage(app *App, id uint) *messagePage {
	m := app.core.GetMessage(id)
	p := &messagePage{
		app:        app,
		id:         id,
		msg:        ui.NewSignal(&m),
		rich:       ui.NewSignal[*mygo.WebView](nil),
		confirm:    ui.NewSignal(false),
		pageHover:  ui.NewSignal(false),
		toolsHover: ui.NewSignal(false),
	}
	opts := windowDefaults("消息内容")
	if m.Type == "note" {
		opts.BackgroundColor = "#FFF8E1"
	} else {
		opts.BackgroundColor = "#ffffff"
	}
	opts.Content = ui.View(p.view)
	p.win = mygo.NewWindow(opts)
	if needsWebView(&m) {
		v, err := p.win.NewWebView(mygo.WebViewOptions{
			URL:             "/index.html?id=" + idString(id),
			BackgroundColor: "#ffffff",
		})
		if err != nil {
			log.Printf("创建富内容 WebView 失败: %v", err)
		} else {
			p.web = v
			p.rich.Set(v)
		}
	}
	return p
}

func (p *messagePage) pageKey() string          { return "message:" + idString(p.id) }
func (p *messagePage) pageWindow() *mygo.Window { return p.win }

func (p *messagePage) cleanup() {
	if p.web != nil {
		p.web.Destroy()
		p.web = nil
	}
}

func (p *messagePage) onEvent(ev core.Event) {
	if ev.Kind != core.EventMessage && ev.Kind != core.EventSettings {
		return
	}
	if ev.Kind == core.EventMessage && ev.Message.ID != 0 && ev.Message.ID != p.id {
		return
	}
	m := p.app.core.GetMessage(p.id)
	if m.ID == 0 {
		p.win.Close()
		return
	}
	p.msg.Set(&m)
	if p.web != nil {
		_ = richUpdated.Broadcast(RichPayload{ID: m.ID})
	}
}

func (p *messagePage) view() {
	m := p.msg.Get()
	if m == nil {
		return
	}
	bg := s.Hex("#FFFFFF")
	titleColor := s.Hex("#333333")
	contentInk := s.Hex("#555555")
	dateColor := s.Hex("#888888")
	md := &detailMarkdown
	if m.Type == "note" {
		bg, titleColor, contentInk, dateColor, md = noteColor, noteInk, noteInk, s.Hex("#8D6E63"), &noteMarkdown
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg)).OnHover(func(in bool) {
		p.pageHover.Set(in)
		if !in {
			p.toolsHover.Set(false)
		}
	}).Children(func() {
		if needsWebView(m) {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 8, 6, 8), s.Gap(0)).Children(func() {
				p.header(m, titleColor, dateColor)
				ui.Dynamic(func() {
					if v := p.rich.Get(); v != nil {
						ui.WebView(v).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Radius(3))
					} else {
						ui.Text("无法创建网页渲染视图").Style(mutedStyle)
					}
				})
			})
		} else {
			ui.ScrollView().Style(fillStyle, s.Background(bg)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(0, 8, 80, 8)).Children(func() {
					p.header(m, titleColor, dateColor)
					switch m.Type {
					case "markdown", "markdata", "note":
						markdown.View(m.Content, md)
					case "chart":
						nativeChartBlock(m.Content)
					case "svg":
						if doc, ok := nativeSVG(m.Content); ok {
							nativeSVGBlock(doc)
						}
					default:
						ui.Text(m.Content).Selectable().Style(s.FontSize(14), s.TextColor(contentInk), s.LineHeight(1.5))
					}
				})
			})
		}
		p.floatingTools(m)
	})
	p.confirmDialog()
}

func (p *messagePage) header(m *db.Msg, titleColor, dateColor s.Color) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 0, 0, 0), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5)).Children(func() {
		if color, ok := themeBorderColor(m.Theme); ok {
			ui.Box().Style(s.Width(4), s.Height(18), s.Background(color))
		}
		ui.Text(m.Title).Style(s.FontSize(16), s.LineHeight(1.4), s.TextColor(titleColor), s.Grow(1), s.MinWidth(0.01))
	})
	if m.Date != "" {
		ui.Box().Style(s.Width(s.Fill), s.Padding(10, 0)).Children(func() {
			ui.Text(m.Date).Style(s.FontSize(12), s.LineHeight(1.4), s.TextColor(dateColor))
		})
	}
}

func (p *messagePage) floatingTools(m *db.Msg) {
	ui.Show(p.pageHover, func() {
		ui.Column().Style(floatingDockStyle(15, 15)).
			OnHover(func(in bool) { p.toolsHover.Set(in) }).Children(func() {
			if m.Type == "note" {
				ui.Show(p.toolsHover, func() {
					floatingCircle("delete", "删除消息", func() { p.confirm.Set(true) })
				})
				floatingCircle("edit", "编辑便签", func() { p.app.openNoteEditor(m.ID) })
				return
			}
			floatingCircle("delete", "删除消息", func() { p.confirm.Set(true) })
		})
	})
}

func (p *messagePage) confirmDialog() {
	ui.AlertDialog(p.confirm, "删除确认", "确定删除这条消息？",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "删除", Destructive: true, OnClick: func() {
			p.app.core.DeleteMessage(p.id)
			p.win.Close()
		}},
	)
}

type nativeChartData struct {
	Type  string    `json:"type"`
	Size  uint      `json:"size"`
	List  []float64 `json:"list"`
	Label []string  `json:"label"`
}

func nativeChartBlock(content string) {
	var data nativeChartData
	if err := json.Unmarshal([]byte(content), &data); err != nil || len(data.List) == 0 {
		ui.Text(content).Selectable().Style(s.FontSize(14), s.TextColor(s.Hex("#333333")))
		return
	}
	for len(data.Label) < len(data.List) {
		data.Label = append(data.Label, fmt.Sprintf("%d", len(data.Label)+1))
	}
	ui.Box().Style(s.Width(s.Fill), s.AspectRatio(1)).Label("消息图表").Draw(func(p *ui.Painter, r ui.Rect) {
		drawLegacyChart(p, r, data)
	})
}

// The original v4 chart was drawn directly on a square HTML canvas. These
// helpers port its axis selection, scaling, labels, colors and shapes rather
// than using a generic chart theme, so existing chart messages look the same.
func drawLegacyChart(p *ui.Painter, r ui.Rect, data nativeChartData) {
	switch data.Type {
	case "bar", "line":
		yAxis := chartYAxis(data.List)
		chartYGrid(p, r, yAxis)
		if data.Type == "bar" {
			chartBars(p, r, yAxis, data.List)
		} else {
			chartLine(p, r, yAxis, data.List)
		}
		chartYLabels(p, r, yAxis)
		chartXLabels(p, r, data.Label)
	case "pie":
		chartPie(p, r, data.List, data.Label)
	}
}

func chartRandomColor() s.Color {
	return s.Hex(fmt.Sprintf("#%06x", rand.IntN(0x1000000)))
}

func chartSeriesColor(i int) s.Color {
	if i == 0 {
		return s.Hex("#46bc99")
	}
	return chartRandomColor()
}

func chartValuePow(value float64) (float64, int) {
	pow := 0
	for value >= 40 {
		value /= 10
		pow++
	}
	for value < 4 && value > 0 {
		value *= 10
		pow--
	}
	return value, pow
}

func chartYAxis(datas []float64) []float64 {
	maxValue, minValue := math.Inf(-1), math.Inf(1)
	for _, v := range datas {
		maxValue = math.Max(maxValue, v)
		minValue = math.Min(minValue, v)
	}
	var temp float64
	switch {
	case maxValue > 0 && minValue > 0:
		temp = maxValue
	case maxValue < 0 && minValue < 0:
		temp = -minValue
	case maxValue == 0 && minValue == 0:
		temp = 1
	default:
		temp = maxValue - minValue
	}
	value, pow := chartValuePow(temp)
	steps := []int{1, 2, 3, 5}
	lines := []int{4, 5, 6, 7, 8}
	excluded := map[int]bool{14: true, 16: true, 21: true, 24: true}
	step, line := 1, 5
found:
	for _, candidateStep := range steps {
		for _, candidateLine := range lines {
			if candidateStep*candidateLine >= int(value) {
				step, line = candidateStep, candidateLine
				if !excluded[candidateStep*candidateLine] {
					break found
				}
			}
		}
	}
	stepValue := math.Pow(10, float64(pow)) * float64(step)
	offset := 0.0
	for minValue < offset {
		offset -= stepValue
	}
	list := make([]float64, 0, line+2)
	for line > 0 {
		axis := stepValue * float64(line)
		if pow < 0 {
			factor := math.Pow(10, float64(-pow))
			axis = math.Round(axis*factor) / factor
		}
		list = append(list, axis+offset)
		line--
	}
	list = append(list, offset)
	for list[0] < maxValue {
		list = append([]float64{list[0] + stepValue}, list...)
	}
	return list
}

func chartFontSize(width float32, normal, max float32) float32 {
	size := width / 132 * normal
	if size > max {
		return max
	}
	return size
}

func chartText(p *ui.Painter, x, y float32, text string, size float32, color s.Color, align, baseline string, halo bool) {
	attrs := s.Of(s.FontSize(size), s.NoWrap(true), s.LineHeight(1))
	layout := p.ShapeText(text, attrs, 0)
	tx := x
	switch align {
	case "center":
		tx -= layout.Width / 2
	case "end":
		tx -= layout.Width
	}
	ty := y
	switch baseline {
	case "middle":
		ty -= layout.Height / 2
	case "bottom":
		ty -= layout.Height
	}
	if halo {
		for _, d := range [][2]float32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, 1}, {-1, 1}, {1, -1}} {
			p.Text(layout, tx+d[0], ty+d[1], s.Hex("#FFFFFF"))
		}
	}
	p.Text(layout, tx, ty, color)
}

func chartYGrid(p *ui.Painter, r ui.Rect, yAxis []float64) {
	total := len(yAxis) - 1
	if total <= 0 {
		return
	}
	dpr := max(p.Scale(), float32(1))
	hp := r.H * dpr
	for i := range yAxis {
		yp := float64(int(float64(i) * float64(hp) / float64(total)))
		if i == 0 {
			yp += 0.5
		} else {
			yp -= 0.5
		}
		y := r.Y + float32(yp)/dpr
		p.Line(r.X, y, r.X+r.W, y, 1/dpr, s.Hex("#eeeeee"))
	}
}

func chartYLabels(p *ui.Painter, r ui.Rect, yAxis []float64) {
	total := len(yAxis) - 1
	if total <= 0 {
		return
	}
	size := chartFontSize(r.W, 6, 10)
	color := s.RGBA(102, 102, 102, 0.5)
	for i, v := range yAxis {
		y := r.Y + r.H - float32(total-i)*r.H/float32(total)
		if i == 0 {
			y++
		}
		baseline := "middle"
		if i == 0 {
			baseline = "top"
		} else if i == total {
			baseline = "bottom"
		}
		chartText(p, r.X, y, fmt.Sprintf("%g", v), size, color, "start", baseline, true)
	}
}

func chartXLabels(p *ui.Painter, r ui.Rect, labels []string) {
	if len(labels) == 0 {
		return
	}
	xWidth := r.W / float32(len(labels))
	size := chartFontSize(r.W, 6, 12)
	color := s.RGBA(51, 51, 51, 0.8)
	for i, v := range labels {
		x := r.X + float32(i)*xWidth + xWidth/2
		chartText(p, x, r.Y+r.H-2, v, size, color, "center", "bottom", true)
	}
}

func chartBars(p *ui.Painter, r ui.Rect, yAxis, datas []float64) {
	maxAxis, minAxis := yAxis[0], yAxis[0]
	for _, v := range yAxis {
		maxAxis, minAxis = math.Max(maxAxis, v), math.Min(minAxis, v)
	}
	xWidth := r.W / float32(len(datas))
	barWidth := xWidth * 0.8
	if barWidth > 30 {
		barWidth = 30
	}
	left := (xWidth - barWidth) / 2
	size := chartFontSize(r.W, 8, 12)
	span := maxAxis - minAxis
	for i, value := range datas {
		x := r.X + float32(i)*xWidth + left
		y := r.Y + r.H - float32((value-minAxis)*float64(r.H)/span)
		barHeight := float32(r.H * float32(value/span))
		top := y
		if barHeight < 0 {
			top = y + barHeight
			barHeight = -barHeight
		}
		p.Fill(ui.Rect{X: x, Y: top, W: barWidth, H: barHeight}, chartSeriesColor(i), 0)
		if value == 0 {
			continue
		}
		xText := r.X + float32(i)*xWidth + xWidth/2
		if value >= 0 {
			yText := y - 1
			if yText < r.Y+size {
				yText = r.Y + size
			}
			chartText(p, xText, yText, fmt.Sprintf("%g", value), size, s.Hex("#333333"), "center", "bottom", true)
		} else {
			yText := y + 1
			if yText > r.Y+r.H-size {
				yText = r.Y + r.H - size
			}
			chartText(p, xText, yText, fmt.Sprintf("%g", value), size, s.Hex("#333333"), "center", "top", true)
		}
	}
}

func chartLine(p *ui.Painter, r ui.Rect, yAxis, datas []float64) {
	maxAxis, minAxis := yAxis[0], yAxis[0]
	for _, v := range yAxis {
		maxAxis, minAxis = math.Max(maxAxis, v), math.Min(minAxis, v)
	}
	xWidth := r.W / float32(len(datas))
	size := chartFontSize(r.W, 8, 12)
	span := maxAxis - minAxis
	var path ui.Path
	for i, value := range datas {
		x := r.X + float32(i)*xWidth + xWidth/2
		y := r.Y + r.H - float32((value-minAxis)*float64(r.H)/span)
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	p.StrokePath(&path, 2, s.Hex("#46bc99"))
	for i, value := range datas {
		x := r.X + float32(i)*xWidth + xWidth/2
		y := r.Y + r.H - float32((value-minAxis)*float64(r.H)/span)
		var dot ui.Path
		dot.Circle(x, y, 3)
		p.FillPath(&dot, s.Hex("#46bc99"))
		if value == 0 {
			continue
		}
		leftValue, rightValue := value, value
		if i > 0 {
			leftValue = datas[i-1]
		}
		if i < len(datas)-1 {
			rightValue = datas[i+1]
		}
		middle := (leftValue + rightValue) / 2
		yText := y - size*0.8
		if value < middle {
			yText = y + size*0.8
		}
		if yText < r.Y+size/2 {
			yText = r.Y + size/2
		} else if yText > r.Y+r.H-size/2 {
			yText = r.Y + r.H - size/2
		}
		chartText(p, x, yText, fmt.Sprintf("%g", value), size, s.Hex("#333333"), "center", "middle", true)
	}
}

func chartPie(p *ui.Painter, r ui.Rect, datas []float64, labels []string) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	radius := min(r.W, r.H) / 2 * 0.9
	size := chartFontSize(r.W, 8, 12)
	labelSize := chartFontSize(r.W, 6, 12)
	tempAngle := -90.0
	total := 0.0
	for _, v := range datas {
		total += math.Abs(v)
	}
	for i, value := range datas {
		color := s.Hex("#f9f9f9")
		angle := 360.0 / float64(len(datas))
		if total > 0 {
			color = chartSeriesColor(i)
			angle = math.Abs(value) / total * 360
		}
		start := (tempAngle + 90) * math.Pi / 180
		end := (tempAngle + angle + 90) * math.Pi / 180
		p.FillPath(chart.Sector(cx, cy, 0, radius, chart.Slice{Start: start, End: end}), color)

		txtAngle := tempAngle + angle/2
		txtRad := txtAngle * math.Pi / 180
		xText := cx + float32(math.Cos(txtRad))*radius/1.5
		yText := cy + float32(math.Sin(txtRad))*radius/1.5
		chartText(p, xText, yText, fmt.Sprintf("%g", value), size, s.Hex("#333333"), "center", "middle", true)

		if i < len(labels) && labels[i] != "" {
			space := float32(0.5)
			rotate := txtAngle + 90
			baseline := "bottom"
			if txtAngle > 15 && txtAngle < 165 {
				rotate -= 180
				baseline = "top"
				space = 1.5
			}
			xLabel := cx + float32(math.Cos(txtRad))*(radius+space)
			yLabel := cy + float32(math.Sin(txtRad))*(radius+space)
			p.Transform(ui.Translation(xLabel, yLabel).Then(ui.Rotation(float32(rotate))), func() {
				chartText(p, 0, 0, labels[i], labelSize, s.Hex("#333333"), "center", baseline, true)
			})
		}
		tempAngle += angle
	}
}
