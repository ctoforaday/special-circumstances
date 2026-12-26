# bench/ocr-granite

A measurement bench, never merged. It reads the committed OCR corpus pages
(`plugins/frank-exchange-of-views/tools/internal/tessocr/testdata/corpus`) with Granite Docling V2 500M, through
LiteRT-LM and through Transformers. Everything downloaded is pinned by sha256 and runs inside gVisor with no network.
