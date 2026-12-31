package main

// Flags de recursos da pilha do Reader (flipkin#2896). Variáveis para os
// testes ligarem e desligarem; em produção valem os padrões abaixo.
// TXT e PDF entram ligados na R1 (confirmação do Rodrigo, 30/12/2026:
// "TXT e PDF ligados na R1"). Contexto/glossário (ereader#98) e paisagem manual
// (ereader#100) entram desligados até a validação no Oasis; Postais segue
// desligado até a retrospectiva por escolha (ereader#101); o envio do diário
// ao app segue desligado até o endpoint e as condições jurídicas estarem prontos;
// voz saiu do protótipo e não tem flag.
var (
	readerFeatureTXT          = true
	readerFeaturePDF          = true
	readerFeatureContext      = false
	readerFeatureLandscape    = false
	readerFeaturePostcards    = false
	readerFeatureJournalShare = false
)
