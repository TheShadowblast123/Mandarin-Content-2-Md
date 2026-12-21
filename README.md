# mc2m — Mandarin Content 2 Markdown

A small terminal-based Go tool that turns Chinese (`.txt`) files into **Obsidian**'s syntax style, wiki‑link Markdown notes for language study `[[…]]`.

Given a folder of Chinese text files, it produces three folders of notes:

- **Content/**  for all text sources
- **Sentences/** for all sentences
- **Words/** for all words

Content files of a pre-existing name are skipped, old notes are only appended to.

## Requirements

- Go 1.21+ (As far as I know)

# Usage
mc2m [notes-directory] [new-content-directory] [optional flag for notes reset if uncommented]
- By default it will assume there is a `./Notes/` directory and a `./New Content/` directory
    - if no such folders exist it will crash and not create them
- I suggest moving 

* Note: use a markdown renderer like Obsidian or Logseq

# Generated Notes

## Content Note
Content/<txt_file_name>.md

```md
# Content
<original text>

# Notes
[[第一句话。]] <!-- links to sentences -->
[[第二句话。]] <!-- links to sentences -->
…
```
image examples of notes sorced from [wikipedia](https://zh.wikipedia.org/wiki/%E6%A0%91):
<img width="752" height="674" alt="image" src="https://github.com/user-attachments/assets/0de19ada-22e3-4b64-a68a-639b25ad4f08" />
<img width="800" height="815" alt="image" src="https://github.com/user-attachments/assets/395b5525-3517-4385-bd4f-db34703cc097" />
---

## Sentence Note

- Sentences are either ended by punctuation or line break
- If there's a quotation, the parser will try to wait for the quote to end to create a sentence
- Spaces aren't kept for reading practice
- Sentences are limited to 255 byte file names

Sentences/<sentence>.md

```md
Sentence: 但这都不是今天要说的重点。

Spaced Sentence: 但 这 都 不是 今天 要 说 的 重点 。

pinyin: dàn zhè dōu bú shì jīn tiān yào shuō de zhòng diǎn

Translation: <!-- intentionally left blank for user purposes -->



Words: [[但]] [[这]] [[都]] [[不是]] [[今天]] [[要]] [[说]] [[的]] [[重点]] <!-- links to words -->

Content: [[<content-name>]] <!-- links to contents containing this sentence -->
…
```
image examples of notes sorced from [wikipedia](https://zh.wikipedia.org/wiki/%E6%A0%91):
<img width="771" height="432" alt="image" src="https://github.com/user-attachments/assets/7753b755-b0c8-44fe-a17a-fdd307823613" />



---

## Word Note
Words/<word>.md
```md
Word: 不是

Pinyin: bù shì, bú shi

Defintion:
- bú shi : fault; blame; 
- bù shì : no; is not; not; 

Sentences: 
[[但这都不是今天要说的重点。]] <!-- links to sentences containing this sentence -->
[[所以真正的游戏脑，不是像森教授书里写的那样…]]
```
image example of notes sorced from [wikipedia](https://zh.wikipedia.org/wiki/%E7%81%AB%E5%BD%B1%E5%BF%8D%E8%80%85):
<img width="771" height="516" alt="image" src="https://github.com/user-attachments/assets/af221ee2-ba37-417c-9e67-4bacd1fbe794" />

- pre-existing notesonly get extra links appended

## Build

```sh
go build -o mc2m .
```
 * note: files are necessary as given. If you have a better dictionary, either edit the embed or rename it the same as all_cedict.json
** Missing‑directory prompt: if Sentences/ or Words/ doesn't exist, loadData asks on stdin whether to proceed (which will overwrite existing notes) or quit. **
   
## libraries

- Chinese word segmentation via [`go-ego/gse`](https://github.com/go-ego/gse)
- Pinyin (with tone marks) via [`go-ego/gpy`](https://github.com/go-ego/gpy), plus custom tone‑mark conversion from numbered pinyin (`ni3 hao3` → `nǐ hǎo`)
- CC‑CEDICT dictionary definitions, **embedded at build time** (`all_cedict.json`)




