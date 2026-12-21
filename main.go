package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/go-ego/gpy"
	"github.com/go-ego/gse"
)

const (
	Red   = "\033[31m"
	Reset = "\033[0m"
)

var seg gse.Segmenter

type Entry struct {
	Simplified  string            `json:"simplified"`
	Traditional string            `json:"traditional"`
	Pinyin      []string          `json:"pinyin"`
	Definitions map[string]string `json:"definitions"`
}
type Dictionary map[string]Entry
type SafeFile struct {
	mu   sync.Mutex
	file *os.File
}

type SafeSlice struct {
	mu    sync.Mutex
	items []string
}

func (s *SafeSlice) AddIfAbsent(item string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Contains(s.items, item) {
		return true
	}
	s.items = append(s.items, item)
	return false
}

func (sf *SafeFile) Write(s string) error {
	sf.mu.Lock()
	defer sf.mu.Unlock()
	if err := sf.file.Truncate(0); err != nil {
		return err
	}
	if _, err := sf.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err := sf.file.WriteString(s)
	return err
}

// Append writes s at the current end of file.
func (sf *SafeFile) Append(s string) error {
	sf.mu.Lock()
	defer sf.mu.Unlock()
	if _, err := sf.file.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	_, err := sf.file.WriteString(s)
	return err
}

func (sf *SafeFile) Close() error {
	sf.mu.Lock()
	defer sf.mu.Unlock()
	return sf.file.Close()
}

type FileRegistry struct {
	mu    sync.Mutex
	files map[string]*SafeFile
}

func NewFileReistry() *FileRegistry {
	return &FileRegistry{files: make(map[string]*SafeFile)}
}

func (r *FileRegistry) Get(path string) (*SafeFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if sf, ok := r.files[path]; ok {
		return sf, nil
	}
	// no O_TRUNC here: Rewrite does the truncation; creation just makes an empty file
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, err
	}
	sf := &SafeFile{file: f}
	r.files[path] = sf
	return sf, nil
}

func (r *FileRegistry) CloseAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, sf := range r.files {
		_ = sf.Close()
	}
	r.files = make(map[string]*SafeFile)
}

var registry = NewFileReistry()

func appendLine(path, line string) {
	sf, err := registry.Get(path)
	if err != nil {
		log.Printf("could not open '%s' due to the following error: %v", path, err)
		return
	}
	if err := sf.Append(line); err != nil {
		log.Printf("could not write to'%s' due to the following error: %v", path, err)
	}
}
func WriteToReigstry(file, inputSource, input, output string) {
	sf, err := registry.Get(file)
	if err != nil {
		log.Printf("While trying to open file '%s' for %s '%s' encountered the following error: %v", file, inputSource, input, err)
		return
	}
	if err := sf.Write(output); err != nil {

		log.Printf("While trying to write to file '%s' for %s '%s' encountered the following error: %v", file, inputSource, input, err)
	}

}

var dict Dictionary

//go:embed all_cedict.json
var cedict []byte

var sentenceData SafeSlice
var wordData SafeSlice

func main() {
	seg.LoadDictEmbed("zh")
	if err := json.Unmarshal(cedict, &dict); err != nil {
		log.Fatal(err)
	}
	// this even simulates the offset
	notesBaseDir := ""
	newContentDir := ""
	if len(os.Args) < 3 {
		//log.Fatalf(Red+"Got args: %s, need 3. [program] [notes directory] [new content directory]"+Reset, os.Args)
		notesBaseDir = "./Notes"
		newContentDir = "./New Content/"

	} else {
		notesBaseDir = os.Args[1]
		newContentDir = os.Args[2]
	}
	entries, err := os.ReadDir(newContentDir)
	if err != nil {
		fmt.Println("Ran into the following error and cannot continue")
		log.Fatal(Red, err, Reset)
	}
	contentPath := filepath.Join(notesBaseDir, "Content")
	err = os.MkdirAll(contentPath, 0755)
	if err != nil {
		fmt.Println("Ran into the following error and cannot continue")
		log.Fatalf("%s%v%s", Red, err, Reset)
	}
	sentencesPath := filepath.Join(notesBaseDir, "Sentences")
	err = os.MkdirAll(sentencesPath, 0755)
	if err != nil {
		fmt.Println("Ran into the following error and cannot continue")
		log.Fatalf("%s%v%s", Red, err, Reset)
	}
	wordsPath := filepath.Join(notesBaseDir, "Words")
	err = os.MkdirAll(wordsPath, 0755)
	if err != nil {
		fmt.Println("Ran into the following error and cannot continue")
		log.Fatalf("%s%v%s", Red, err, Reset)
	}
	// ONLY UNCOMMENT FOR TESTING PORPOISES
	/*
		//if len(os.Args) > 3 {
		fmt.Println("Activated temporary testing mode, deleting all previous files")
		clearDir(contentPath)
		clearDir(sentencesPath)
		clearDir(wordsPath)
		//}
		//*/
	inputs := make(map[string]string)
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".txt") {
			continue
		}
		path := filepath.Join(newContentDir, entry.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			log.Printf(Red+"Failed to read %s: %v"+Reset, path, err)
			continue
		}
		name := strings.Split(entry.Name(), ".")[0]
		preExist := filepath.Join(contentPath, name) + ".md"
		info, err := os.Stat(preExist)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Printf(Red+"Encountered following error when working with file '%s' and therefore skipping file: %v\n"+Reset, entry.Name(), err)
			continue
		}
		if info != nil {
			if !info.IsDir() {
				continue
			}
		}
		inputs[name] = string(content)
	}

	fmt.Println(len(inputs))
	var jump, bail bool

	//This code was meant to possibly combat content markdown issues
	//As this problem has long since been solved in another manner, it has been abandoned
	//in a much older state. use SafeSlice if you wish to bring it back and
	//concurrently write

	//contentData := []string{}
	//Read Old Information
	/*jump, bail := loadData(contentPath, &contentData)
	if bail {
		return:
	}
	if jump {
		goto Write
	}*/
	jump, bail = loadData(sentencesPath, &sentenceData.items)

	if bail {
		fmt.Println("bailed sentences")
		return
	}
	if jump {
		goto Write
	}
	_, bail = loadData(wordsPath, &wordData.items)

	if bail {
		fmt.Println("bailed words")
		return
	}
Write:
	//Write New information
	var wg sync.WaitGroup
	for name, content := range inputs {
		divider(name)
		for _, sentenceO := range ContentParse(content, contentPath, name) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sentence := removeReserved(sentenceO)
				if sentenceData.AddIfAbsent(sentence) {
					appendLine(filepath.Join(sentencesPath, sentence)+".md", fmt.Sprintf("[[%s]] \n", name))
					return
				}
				var currentSentence SafeSlice
				//only SentenceParse requires the original sentence to keep punctuation in the original sentence and not change meaning
				for _, word := range SentenceParse(sentenceO, sentencesPath, name) {
					wg.Add(1)
					go func() {
						defer wg.Done()
						if currentSentence.AddIfAbsent(word) {
							return
						}
						if wordData.AddIfAbsent(word) {
							appendLine(filepath.Join(wordsPath, word)+".md", fmt.Sprintf("[[%s]] \n", sentence))
							return
						}
						WordParse(word, wordsPath, sentence)
					}()
				}
			}()
		}
		wg.Wait()
		registry.CloseAll()
		divider("")
	}
}
func clearDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Printf(Red+"encountered error: %v\n"+Reset, err)
		return
	}
	for _, entry := range entries {
		err = os.RemoveAll(filepath.Join(dir, entry.Name()))
		if err != nil {
			fmt.Printf(Red+"encountered error: %v\n"+Reset, err)
			continue
		}
	}
}

func loadData(path string, data *[]string) (bool, bool) {
	entries, err := os.ReadDir(path)
	if err != nil {
		var write string
	Loop:
		log.Printf(Red+"Trying to check for notes in '%s' We have encountered the following error: %v\n"+Reset, path, err)
		fmt.Print("We can skip checking for pre-existing notes, but all old notes will be completely overwritten\n Continue? y/n\n")
		_, e := fmt.Scanln(&write)
		valid := []string{"y", "n", "Y", "N"}
		if e != nil {
			fmt.Printf("Invalid input: %v\n", err)
			goto Loop
		}
		if !slices.Contains(valid, write) {
			fmt.Printf("Invalid input: %s\n", write)
			goto Loop
		}
		if write == "y" || write == "Y" {
			return true, false
		} else {
			fmt.Println("Quiting without making notes")
			return false, true
		}
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			continue
		}
		name := strings.Split(entry.Name(), ".")[0]
		*data = append(*data, name)

	}
	fmt.Println(*data)
	return false, false
}
func divider(s string) {
	if s == "" {
		fmt.Printf("\n=================\nEND")
		return
	}
	fmt.Printf("\n=================\n%s\n=================\n", s)
}
func ContentParse(input, path, contentName string) []string {
	outfile := filepath.Join(path, contentName) + ".md"
	endPunct := []rune{'。', '.', '!', '?', '？', '！'}
	pairPunct := []rune{'\'', '"', '《', '‘', '“', '﹏', '“', '‘'}
	matchPunct := []rune{'\'', '"', '》', '’', '”', '﹏', '”', '’'}
	lines := strings.Split(input, "\n")
	file := make([]string, 0, len(lines)*2+5)
	file = append(file, []string{"# Content", ""}...)
	file = append(file, strings.Split(input, "\n")...)
	file = append(file, []string{"", "", "", "# Notes"}...)
	output := []string{}
	sentence := []rune{}
	matcher := -1
	hadEndPunct := false

	for _, i := range input {
		if i == ' ' {
			continue
		}
		if !unicode.Is(unicode.Punct, i) {
			if i == '\n' || i == '\r' {
				matcher = -1
				hadEndPunct = false
				if len(sentence) <= 1 || !hasHan(sentence) {

					sentence = []rune{}
					continue
				}
				ss := strings.TrimSpace(string(sentence))
				if canAdd(sentence, output) {
					output = append(output, ss)
					file = append(file, fileMD(ss))
				}
				sentence = []rune{}
				continue
			}
			sentence = append(sentence, i)
			continue

		}
		if matcher != -1 {

			if i == matchPunct[matcher] {
				matcher = -1
				sentence = append(sentence, i)
				if hadEndPunct {
					ss := strings.TrimSpace(string(sentence))
					if canAdd(sentence, output) {
						output = append(output, ss)
						file = append(file, fileMD(ss))
					}
					sentence = []rune{}
					hadEndPunct = false
					continue
				}
				continue
			}
			if slices.Contains(endPunct, i) {
				sentence = append(sentence, i)
				hadEndPunct = true
				continue
			}

			sentence = append(sentence, i)
			continue
		}
		if hadEndPunct {
			if len(sentence) <= 1 || !hasHan(sentence) {
				sentence = []rune{}
				hadEndPunct = false
				continue
			}

			hadEndPunct = false
			ss := strings.TrimSpace(string(sentence))
			if canAdd(sentence, output) {
				output = append(output, ss)
				file = append(file, fileMD(ss))
			}
			sentence = []rune{i}
			continue

		}
		if slices.Contains(endPunct, i) {
			if len(sentence) <= 1 || !hasHan(sentence) {
				sentence = []rune{}
				hadEndPunct = false
				continue
			}
			hadEndPunct = false
			sentence = append(sentence, i)
			ss := strings.TrimSpace(string(sentence))
			if canAdd(sentence, output) {
				output = append(output, ss)
				file = append(file, fileMD(ss))
			}
			sentence = []rune{}
			continue
		}

		for idx, p := range pairPunct {
			if i == p {
				matcher = idx
				break
			}
		}
		sentence = append(sentence, i)
	}

	log.Printf("Attempting to write notes to %s", outfile)
	err := os.WriteFile(outfile, []byte(strings.Join(file, "\n")+"\n"), 0644)
	if err != nil {
		fmt.Printf(Red+"%v"+Reset+"\n", err)
	}
	//fmt.Printf("created %s\n", outfile)
	return output
}
func canAdd(input []rune, collection []string) bool {
	for _, c := range collection {
		temp := []rune(c)
		if slices.Equal(temp, input) {
			return false
		}
	}

	return true
}
func fileMD(unclean string) string {
	cleaned := removeReserved(unclean)
	return fmt.Sprintf("[[%s]]", cleaned)

}
func hasHan(sentence []rune) bool {
	for _, s := range sentence {
		if unicode.Is(unicode.Han, s) {
			return true
		}
	}
	return false
}

func SentenceParse(input, path, contentName string) []string {
	outfile := filepath.Join(path, removeReserved(input)) + ".md"
	file := fmt.Sprintf("Sentence: %s\n\nSpaced Sentence: ", input)
	output := []string{}
	res := seg.Cut(input, true)
	words := ""
	a := gpy.NewArgs()
	a.Style = gpy.Tone
	out := ""
	for i, r := range res {

		file += fmt.Sprintf("%s ", r)
		var firstRune rune
		for _, c := range r {
			firstRune = c
			break
		}
		if unicode.Is(unicode.Han, firstRune) {
			words += fmt.Sprintf("[[%s]] ", r)
			output = append(output, r)
		}
		if i == len(res)-1 {
			file += fmt.Sprintf("\n\n")
		}
		b := gpy.Pinyin(r, a)
		length := len(b) - 1
		for j, c := range b {
			for i, d := range c {
				if i > 0 {
					out += "/"
				}
				out += d
			}
			if j == length {
				out += " "
				break
			}
		}
	}
	file += fmt.Sprintf("pinyin: %s\n\nTranslation: \n\n\n\nWords: %s\n\nContent: [[%s]]\n", out, words, contentName)
	log.Printf("Attempting to write notes to %s", outfile)
	WriteToReigstry(outfile, "sentence", input, file)

	//fmt.Printf("created %s\n", outfile)
	return output
}
func removeReserved(input string) string {
	reserved := []rune{'<', '\r', '>', '[', ']', 't', ':', '"', '/', '\\', '|', '?', '*', '!', '@', '#', '$', '\n', '%', '&', '+', '~', '{', '}', 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30}
	magicNumber := 255 // this is max  byte count for a file name on linux
	clean := []rune{}
	for _, i := range input {
		if slices.Contains(reserved, i) {
			continue
		}
		byteCount := utf8.RuneLen(i)
		if magicNumber-byteCount < 0 {
			break
		}
		clean = append(clean, i)
		magicNumber -= byteCount
	}

	return strings.TrimSpace(string(clean))
}
func WordParse(input, path, sentence string) {
	outfile := filepath.Join(path, input) + ".md"
	output := fmt.Sprintf("Word: %s\n\n", input)
	//fmt.Println(outfile)

	pinyins := ""
	definitions := ""
	data, ok := dict[input]
	if !ok {
		// TODO: UN COMMENT PLEAZ
		output += fmt.Sprintf("Pinyin: \n\nDefintion: \n\nSentence: \n[[%s]]\n", sentence)
		//log.Printf("Attempting to write blank stub to %s", outfile)
		WriteToReigstry(outfile, "word", input, output)
		return
	}
	pinyinLast := len(data.Pinyin) - 1
	for i, pinyin := range data.Pinyin {
		pinyins += strings.ReplaceAll(ConvertNumberedPinyin(pinyin), " ", "")
		if i < pinyinLast {
			pinyins += ", "
		}
	}
	defsLast := len(data.Definitions) - 1
	i := 0
	for p, def := range data.Definitions {
		definitions += fmt.Sprintf("- %s : %s", ConvertNumberedPinyin(p), def)
		if i < defsLast {
			definitions += "\n"
		}
		i++
	}
	//log.Printf("Attempting to write to %s", outfile)
	output += fmt.Sprintf("Pinyin: %s\n\nDefintion:\n%s\n\nSentences: \n[[%s]]\n", pinyins, definitions, sentence)
	WriteToReigstry(outfile, "word", input, output)

	//fmt.Printf("created %s\n", outfile)
}

var toneMap = map[rune][]rune{
	'a': {'ā', 'á', 'ǎ', 'à', 'a'},
	'e': {'ē', 'é', 'ě', 'è', 'e'},
	'i': {'ī', 'í', 'ǐ', 'ì', 'i'},
	'o': {'ō', 'ó', 'ǒ', 'ò', 'o'},
	'u': {'ū', 'ú', 'ǔ', 'ù', 'u'},
	'ü': {'ǖ', 'ǘ', 'ǚ', 'ǜ', 'ü'},
	'A': {'Ā', 'Á', 'Ǎ', 'À', 'A'},
	'E': {'Ē', 'É', 'Ě', 'È', 'E'},
	'I': {'Ī', 'Í', 'Ǐ', 'Ì', 'I'},
	'O': {'Ō', 'Ó', 'Ǒ', 'Ò', 'O'},
	'U': {'Ū', 'Ú', 'Ǔ', 'Ù', 'U'},
	'Ü': {'Ǖ', 'Ǘ', 'Ǚ', 'Ǜ', 'Ü'},
}

// ConvertNumberedPinyin converts words ending in tone numbers 1-5 to diacritics.
func ConvertNumberedPinyin(input string) string {
	// Matches letters (including v, ü, and u:) followed by a tone digit 1-5
	re := regexp.MustCompile(`(?i)([a-zü:]+)([1-5])`)

	return re.ReplaceAllStringFunc(input, func(match string) string {
		tone := int(match[len(match)-1] - '1') // Convert '1'-'5' to 0-4 index
		syllable := match[:len(match)-1]

		// Normalize 'v' and 'u:' to 'ü'
		syllable = strings.ReplaceAll(syllable, "u:", "ü")
		syllable = strings.ReplaceAll(syllable, "U:", "Ü")
		syllable = strings.ReplaceAll(syllable, "v", "ü")
		syllable = strings.ReplaceAll(syllable, "V", "Ü")

		// Neutral tone (5) requires no diacritic
		if tone == 4 {
			return syllable
		}

		runes := []rune(syllable)
		targetIdx := findVowelIndex(runes)

		if targetIdx != -1 {
			if replacements, exists := toneMap[runes[targetIdx]]; exists {
				runes[targetIdx] = replacements[tone]
			}
		}

		return string(runes)
	})
}

// findVowelIndex determines which vowel gets the tone mark based on standard Pinyin rules.
func findVowelIndex(runes []rune) int {
	lower := []rune(strings.ToLower(string(runes)))

	// Rule 1: 'a' or 'e' always takes the tone mark
	for i, r := range lower {
		if r == 'a' || r == 'e' {
			return i
		}

	}

	// Rule 2: In 'ou', 'o' takes the tone mark
	for i := range len(lower) - 1 {
		if lower[i] == 'o' && lower[i+1] == 'u' {
			return i
		}
	}

	// Rule 3: Otherwise, the last vowel takes the tone mark
	for i := len(lower) - 1; i >= 0; i-- {
		if strings.ContainsRune("iouü", lower[i]) {
			return i
		}
	}

	return -1
}
