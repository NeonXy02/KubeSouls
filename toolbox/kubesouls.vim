" Colors of the game for vi. Only the 16 basic ones, which follow the theme.
highlight clear
if exists('syntax_on')
  syntax reset
endif
let g:colors_name = 'kubesouls'

highlight Normal       ctermfg=NONE ctermbg=NONE
highlight LineNr       ctermfg=8    ctermbg=NONE
highlight CursorLineNr ctermfg=11   ctermbg=NONE cterm=bold
highlight CursorLine   ctermbg=NONE cterm=NONE
highlight StatusLine   ctermfg=15   ctermbg=0    cterm=NONE
highlight ModeMsg      ctermfg=0    ctermbg=11   cterm=bold
highlight NonText      ctermfg=8
highlight SpecialKey   ctermfg=9
highlight MatchParen   ctermfg=11   ctermbg=NONE cterm=bold,underline
highlight Search       ctermfg=0    ctermbg=11
highlight IncSearch    ctermfg=0    ctermbg=14   cterm=NONE
highlight Visual       ctermfg=0    ctermbg=14
highlight Error        ctermfg=0    ctermbg=9
highlight ErrorMsg     ctermfg=9    ctermbg=NONE cterm=bold
highlight WarningMsg   ctermfg=11   ctermbg=NONE

highlight Comment      ctermfg=8    cterm=italic
highlight Constant     ctermfg=10
highlight String       ctermfg=10
highlight Number       ctermfg=13
highlight Boolean      ctermfg=13   cterm=bold
highlight Identifier   ctermfg=14   cterm=NONE
highlight Statement    ctermfg=11   cterm=NONE
highlight PreProc      ctermfg=13
highlight Type         ctermfg=12   cterm=NONE
highlight Special      ctermfg=11

highlight yamlBlockMappingKey       ctermfg=14 cterm=bold
highlight yamlFlowMappingKey        ctermfg=14 cterm=bold
highlight yamlKeyValueDelimiter     ctermfg=7
highlight yamlBlockCollectionItemStart ctermfg=11 cterm=bold
highlight yamlPlainScalar           ctermfg=10
highlight yamlInteger               ctermfg=13
highlight yamlFloat                 ctermfg=13
highlight yamlBool                  ctermfg=13 cterm=bold
highlight yamlNull                  ctermfg=13 cterm=bold
highlight kubesoulsTab              ctermfg=0 ctermbg=9
