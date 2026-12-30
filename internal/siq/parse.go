package siq

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Open читает пак и распаковывает нужные ему медиафайлы в mediaDir.
//
// Разбор синхронный и строгий к структуре, но терпимый к содержимому:
// битая ссылка на медиа или пустой вопрос не роняют импорт, а попадают
// в Pack.Warnings. Игра не должна падать посреди партии из-за файла.
func Open(siqPath, mediaDir string) (*Pack, error) {
	zr, err := zip.OpenReader(siqPath)
	if err != nil {
		return nil, fmt.Errorf("открыть пак: %w", err)
	}
	defer zr.Close()

	return parse(&zr.Reader, mediaDir)
}

// Read разбирает пак из уже открытого источника. Используется, когда файл
// загружен по HTTP и лежит во временном файле.
func Read(r io.ReaderAt, size int64, mediaDir string) (*Pack, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("прочитать пак: %w", err)
	}
	return parse(zr, mediaDir)
}

func parse(zr *zip.Reader, mediaDir string) (*Pack, error) {
	content, err := readContentXML(zr)
	if err != nil {
		return nil, err
	}

	var doc xPackage
	if err := xml.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("разобрать content.xml: %w", err)
	}

	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		return nil, fmt.Errorf("создать папку медиа: %w", err)
	}

	p := &parser{
		zip:       newZipIndex(zr),
		mediaDir:  mediaDir,
		byZipName: make(map[string]string),
		pack: &Pack{
			Name:     strings.TrimSpace(doc.Name),
			Media:    make(map[string]*Media),
			MediaDir: mediaDir,
		},
	}

	for _, r := range doc.Rounds {
		p.round(r)
	}

	if len(p.pack.Rounds) == 0 {
		return nil, fmt.Errorf("в паке нет играбельных раундов")
	}
	return p.pack, nil
}

// readContentXML достаёт content.xml и снимает BOM.
//
// Файл начинается с EF BB BF, а encoding/xml на нём спотыкается — он видит
// мусор перед объявлением документа.
func readContentXML(zr *zip.Reader) ([]byte, error) {
	f, err := zr.Open("content.xml")
	if err != nil {
		return nil, fmt.Errorf("в архиве нет content.xml: %w", err)
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("прочитать content.xml: %w", err)
	}
	return bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}), nil
}

type parser struct {
	zip      *zipIndex
	mediaDir string
	pack     *Pack

	// byZipName — уже распакованные файлы, чтобы одно и то же медиа,
	// использованное в двух вопросах, не извлекалось дважды.
	byZipName map[string]string
	nextID    int
}

func (p *parser) warnf(format string, args ...any) {
	p.pack.Warnings = append(p.pack.Warnings, fmt.Sprintf(format, args...))
}

func (p *parser) round(xr xRound) {
	out := Round{Name: strings.TrimSpace(xr.Name)}
	final := strings.EqualFold(strings.TrimSpace(xr.Type), "final")
	if final && p.pack.Final != nil {
		p.warnf("повторный финальный раунд %q пропущен", out.Name)
		return
	}
	for _, xt := range xr.Themes {
		if t, ok := p.theme(xt); ok {
			if final && len(t.Questions) > 1 {
				p.warnf("финал, тема %q: выбран первый вопрос по стоимости", t.Name)
				t.Questions = t.Questions[:1]
			}
			out.Themes = append(out.Themes, t)
		}
	}
	if len(out.Themes) == 0 {
		p.warnf("раунд %q пропущен: не осталось играбельных тем", out.Name)
		return
	}
	if final {
		if out.Name == "" {
			out.Name = "Финальный раунд"
		}
		p.pack.Final = &out
	} else {
		p.pack.Rounds = append(p.pack.Rounds, out)
	}
}

func (p *parser) theme(xt xTheme) (Theme, bool) {
	out := Theme{
		Name:    strings.TrimSpace(xt.Name),
		Comment: strings.TrimSpace(xt.Comment),
	}
	for _, xq := range xt.Questions {
		if q, ok := p.question(out.Name, xq); ok {
			out.Questions = append(out.Questions, q)
		}
	}
	if len(out.Questions) == 0 {
		p.warnf("тема %q пропущена: не осталось играбельных вопросов", out.Name)
		return Theme{}, false
	}

	// Сетка рисуется по возрастанию стоимости, а порядок в файле не гарантирован.
	sort.SliceStable(out.Questions, func(i, j int) bool {
		return out.Questions[i].Price < out.Questions[j].Price
	})
	return out, true
}

// question разбирает вопрос в любой из двух версий формата.
//
// Версию определяем по наличию <params>, а не по атрибуту version пакета:
// структура надёжнее объявления.
func (p *parser) question(theme string, xq xQuestion) (Question, bool) {
	q := Question{
		Price:   xq.Price,
		Special: specialOf(xq),
	}

	for _, ans := range xq.Answers {
		if s := strings.TrimSpace(ans); s != "" {
			q.Answers = append(q.Answers, s)
		}
	}

	if len(xq.Params) > 0 {
		p.contentV5(theme, xq, &q)
	} else {
		p.scenarioV4(theme, xq, &q)
	}

	if len(q.Scenario) == 0 {
		p.warnf("вопрос %s / %d пропущен: пустой сценарий", theme, xq.Price)
		return Question{}, false
	}
	if len(q.Answers) == 0 {
		p.warnf("вопрос %s / %d: нет правильного ответа", theme, xq.Price)
	}
	return q, true
}

// scenarioV4 читает <scenario> с атомами. marker делит его: до него —
// вопрос, после — раскрытие ответа.
func (p *parser) scenarioV4(theme string, xq xQuestion, q *Question) {
	target := &q.Scenario
	for _, xa := range xq.Atoms {
		if strings.EqualFold(xa.Type, "marker") {
			target = &q.Reveal
			continue
		}
		if a, ok := p.atom(theme, xq.Price, xa.Type, xa.Text, true); ok {
			*target = append(*target, a)
		}
	}
}

// contentV5 читает <params>. Здесь вопрос и ответ разделены явно, marker
// не нужен.
func (p *parser) contentV5(theme string, xq xQuestion, q *Question) {
	for _, param := range xq.Params {
		switch param.Name {
		case "question":
			q.Scenario = append(q.Scenario, p.items(theme, xq.Price, param.Items)...)
		case "answer":
			q.Reveal = append(q.Reveal, p.items(theme, xq.Price, param.Items)...)
		case "answerOptions":
			p.options(param, q)
		}
	}
}

// options разбирает варианты ответа версии 5.
//
// В таких вопросах <right><answer> содержит букву варианта, а не текст,
// поэтому варианты обязаны попасть на экран — иначе отвечать не на что.
// Заодно текст правильного варианта принимается как ответ наравне с буквой:
// человек скорее напишет «2007», чем «C».
func (p *parser) options(param xParam, q *Question) {
	var lines []string
	texts := make(map[string]string, len(param.Group))

	for _, opt := range param.Group {
		text := strings.TrimSpace(joinItems(opt.Items))
		if text == "" {
			continue
		}
		texts[strings.ToUpper(opt.Name)] = text
		lines = append(lines, opt.Name+": "+text)
	}
	if len(lines) == 0 {
		return
	}

	q.Scenario = append(q.Scenario, Atom{Kind: AtomText, Text: strings.Join(lines, "\n")})
	for _, ans := range q.Answers {
		if text, ok := texts[strings.ToUpper(strings.TrimSpace(ans))]; ok {
			q.Answers = append(q.Answers, text)
		}
	}
}

func (p *parser) items(theme string, price int, items []xItem) []Atom {
	var out []Atom
	for _, it := range items {
		// Нессылочный медиаэлемент — это внешний адрес, а мы играем только
		// из архива.
		isRef := strings.EqualFold(strings.TrimSpace(it.IsRef), "true")
		if a, ok := p.atom(theme, price, it.Type, it.Text, isRef); ok {
			out = append(out, a)
		}
	}
	return out
}

func joinItems(items []xItem) string {
	parts := make([]string, 0, len(items))
	for _, it := range items {
		if s := strings.TrimSpace(it.Text); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " ")
}

// atom собирает атом из общей для обеих версий тройки: тип, текст и признак
// «это ссылка на файл архива».
func (p *parser) atom(theme string, price int, rawKind, rawText string, isRef bool) (Atom, bool) {
	kind := atomKind(rawKind)
	text := strings.TrimSpace(rawText)

	if kind == AtomText {
		if text == "" {
			return Atom{}, false
		}
		return Atom{Kind: AtomText, Text: text}, true
	}

	if !isRef {
		p.warnf("вопрос %s / %d: медиа %q лежит не в паке, пропускаем", theme, price, text)
		return Atom{}, false
	}

	// В версии 4 ссылка помечена ведущей @, в версии 5 — атрибутом isRef.
	ref := strings.TrimPrefix(text, "@")
	if ref == "" {
		p.warnf("вопрос %s / %d: пустая ссылка на медиа", theme, price)
		return Atom{}, false
	}

	id, err := p.media(kind, ref)
	if err != nil {
		p.warnf("вопрос %s / %d: %v", theme, price, err)
		return Atom{}, false
	}
	return Atom{Kind: kind, MediaID: id}, true
}

// media находит файл в архиве, распаковывает его и возвращает ID.
func (p *parser) media(kind AtomKind, ref string) (string, error) {
	zf, ok := p.zip.lookup(mediaDirOf(kind), ref)
	if !ok {
		return "", fmt.Errorf("медиа %q не найдено в архиве", ref)
	}
	if id, ok := p.byZipName[zf.Name]; ok {
		return id, nil
	}

	p.nextID++
	id := fmt.Sprintf("m%d", p.nextID)
	ext := strings.ToLower(filepath.Ext(ref))
	dst := filepath.Join(p.mediaDir, id+ext)

	size, err := extract(zf, dst)
	if err != nil {
		return "", fmt.Errorf("распаковать %q: %w", ref, err)
	}

	p.pack.Media[id] = &Media{
		ID:          id,
		Kind:        kind,
		Name:        ref,
		Path:        dst,
		ContentType: contentType(ext),
		Size:        size,
	}
	p.byZipName[zf.Name] = id
	return id, nil
}

func extract(zf *zip.File, dst string) (int64, error) {
	src, err := zf.Open()
	if err != nil {
		return 0, err
	}
	defer src.Close()

	out, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	defer out.Close()

	n, err := io.Copy(out, src)
	if err != nil {
		return 0, err
	}
	return n, out.Close()
}

// zipIndex — записи архива, разложенные по декодированным именам.
//
// Имена в архиве percent-encoded ("Images/STRAY%20%D0%BE...jpg"), а ссылки
// в XML — нет ("@STRAY ответ.jpg"). Кодировать ссылку обратно ненадёжно:
// кодирование зависит от того, чем пак собирали. Поэтому декодируем один раз
// имена архива и ищем по ним.
type zipIndex struct {
	byName  map[string]*zip.File
	byLower map[string]*zip.File
}

func newZipIndex(zr *zip.Reader) *zipIndex {
	idx := &zipIndex{
		byName:  make(map[string]*zip.File, len(zr.File)),
		byLower: make(map[string]*zip.File, len(zr.File)),
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		dir, base := path.Split(f.Name)
		dir = strings.TrimSuffix(dir, "/")

		names := []string{base}
		if decoded, err := url.PathUnescape(base); err == nil && decoded != base {
			names = append(names, decoded)
		}
		for _, n := range names {
			key := dir + "/" + n
			if _, exists := idx.byName[key]; !exists {
				idx.byName[key] = f
			}
			lower := strings.ToLower(key)
			if _, exists := idx.byLower[lower]; !exists {
				idx.byLower[lower] = f
			}
		}
	}
	return idx
}

func (z *zipIndex) lookup(dir, name string) (*zip.File, bool) {
	if f, ok := z.byName[dir+"/"+name]; ok {
		return f, true
	}
	// Паки собирают разные редакторы, регистр расширения гуляет.
	f, ok := z.byLower[strings.ToLower(dir+"/"+name)]
	return f, ok
}

func atomKind(t string) AtomKind {
	switch strings.ToLower(t) {
	case "image":
		return AtomImage
	case "video":
		return AtomVideo
	case "voice", "audio":
		return AtomAudio
	default:
		// Пустой тип — обычный текст. Незнакомые типы (say и прочее)
		// тоже показываем как текст, это безопаснее, чем терять вопрос.
		return AtomText
	}
}

func mediaDirOf(k AtomKind) string {
	switch k {
	case AtomImage:
		return "Images"
	case AtomVideo:
		return "Video"
	case AtomAudio:
		return "Audio"
	default:
		return ""
	}
}

// specialOf понимает оба написания: в версии 4 тип лежит в дочернем узле
// (auction, bagcat), в версии 5 — в атрибуте вопроса (stake, secret).
func specialOf(xq xQuestion) Special {
	name := xq.TypeAttr
	if xq.Type != nil && name == "" {
		name = xq.Type.Name
	}

	switch strings.ToLower(strings.TrimSpace(name)) {
	case "auction", "stake":
		return SpecialAuction
	case "bagcat", "secret":
		return SpecialBagcat
	default:
		return SpecialNone
	}
}

// contentType задан таблицей, а не mime.TypeByExtension: на Windows тот лезет
// в реестр и отвечает по-разному на разных машинах.
func contentType(ext string) string {
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a":
		return "audio/mp4"
	case ".ogg":
		return "audio/ogg"
	case ".wav":
		return "audio/wav"
	default:
		return "application/octet-stream"
	}
}
