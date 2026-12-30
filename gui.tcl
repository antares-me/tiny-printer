package require Tk 8.6
lassign $argv exe device dir
set png [file join $dir preview.png]
set mode text
set previous text
array set content {text {} qr {} barcode {}}
set size 28
set frameKeys {none clip cat leaf night post pixel purity}
set checklist 0
set density 93
set busy 0
set valid 0
set charge "Заряд —"
set status "Готово"
set details ""
set tape ""
set timer ""
set bg #f3f5f7
set ink #182938
set teal #006c61
wm title . "tp    •    MXW-W5"
wm minsize . 850 575
wm geometry . [format "%dx%d" [expr {max(850,min(1020,[winfo screenwidth .]-80))}] [expr {max(575,min(790,[winfo screenheight .]-110))}]]
. configure -bg $bg
ttk::style theme use clam
font create body -family {DejaVu Sans} -size 10
font create title -family {DejaVu Sans} -size 17 -weight bold
ttk::style configure . -font body -background $bg -foreground $ink
ttk::style configure TButton -padding {10 7}
ttk::style configure Accent.TButton -background $teal -foreground white -padding {18 10}
ttk::style map Accent.TButton -background {disabled #a7b5b6 active #005448} -foreground {disabled white}
ttk::style configure TRadiobutton -padding {5 7} -indicatoron 0
ttk::style map TRadiobutton -background {selected #ceebe5 active #e4eaee} -foreground {selected #005448}
ttk::style configure Title.TLabel -font title
ttk::style configure Note.TLabel -foreground #53687a
ttk::frame .top -padding {20 16}
pack .top -side top -fill x
ttk::label .top.name -text "tp" -style Title.TLabel
ttk::label .top.label -text "Принтер"
ttk::entry .top.addr -textvariable device -width 21
ttk::button .top.save -text "Запомнить" -command savePrinter
ttk::button .top.test -text "Проверить" -command {sendJob status}
ttk::label .top.bat -textvariable charge -width 17 -anchor e
pack .top.name -side left -padx {0 28}
pack .top.label .top.addr .top.save .top.test -side left -padx 4
pack .top.bat -side right
ttk::frame .foot -padding {20 14}
pack .foot -side bottom -fill x
ttk::button .foot.print -text "Печать" -style Accent.TButton -command {sendJob print}
ttk::button .foot.save -text "Сохранить PNG" -command exportPNG
ttk::label .foot.msg -textvariable status -wraplength 520
pack .foot.print .foot.save -side right -padx 5
pack .foot.msg -side left -fill x -expand 1
ttk::frame .right -padding {0 4 20 0}
pack .right -side right -fill y
ttk::frame .right.header
pack .right.header -fill x -pady 6
ttk::label .right.header.caption -textvariable details -style Note.TLabel
ttk::label .right.header.length -textvariable tape -foreground $teal
pack .right.header.length -side right
pack .right.header.caption -side left
canvas .right.view -width 416 -height 400 -bg #dce3e8 -highlightthickness 0 -yscrollcommand {.right.bar set}
ttk::scrollbar .right.bar -command {.right.view yview}
pack .right.bar -side right -fill y
pack .right.view -fill both -expand 1
image create photo paper
.right.view create image 16 16 -anchor nw -image paper
bind .right.view <Button-4> {.right.view yview scroll -1 units}
bind .right.view <Button-5> {.right.view yview scroll 1 units}
ttk::frame .left -padding {20 4 20 0}
pack .left -fill both -expand 1
ttk::frame .left.tabs
pack .left.tabs -fill x -pady {0 12}
foreach {key label} {text Текст image Фото qr QR-код barcode {Code 128} columns Колонки} {
 ttk::radiobutton .left.tabs.$key -variable mode -value $key -text $label -command switchMode
 pack .left.tabs.$key -side left -fill x -expand 1
}
ttk::frame .left.decor
ttk::label .left.decor.label -text "Рамка"
ttk::combobox .left.decor.select -state readonly -width 15 -values {{Без рамки} Планшет Котик Листья {Луна и звёзды} Письмо Сердечки {Печать чистоты}}
.left.decor.select current 0
bind .left.decor.select <<ComboboxSelected>> {schedule}
ttk::checkbutton .left.decor.list -text "Список дел" -variable checklist -command schedule
pack .left.decor.label .left.decor.select .left.decor.list -side left -padx {0 8}
ttk::label .left.hint -style Note.TLabel
pack .left.hint -anchor w -pady 5
ttk::frame .left.options
pack .left.options -side bottom -fill x -pady 12
foreach {key label from to} {size Размер 8 96 density Плотность 1 255} {
 ttk::label .left.options.l$key -text $label
 ttk::spinbox .left.options.$key -width 5 -from $from -to $to -textvariable $key
 pack .left.options.l$key .left.options.$key -side left -padx {0 8}
}
text .left.input -font body -width 32 -height 9 -wrap word -undo 1 -padx 12 -pady 12 -relief flat -highlightthickness 1 -highlightbackground #c2ced6
source -encoding utf-8 [file join $dir photos.tcl]
source -encoding utf-8 [file join $dir editor.tcl]
source -encoding utf-8 [file join $dir columns.tcl]
source -encoding utf-8 [file join $dir draft.tcl]
proc switchMode {} {
 global mode previous content
 if {$previous ne $mode} {
  if {$previous eq "text"} {editor::leave}
  if {$previous ni {image columns}} {set content($previous) [.left.input get 1.0 end-1c]}
  if {$mode ni {image columns}} {
   .left.input delete 1.0 end
   .left.input insert 1.0 $content($mode)
   .left.input edit reset
   if {$mode eq "text"} {editor::enter}
  }
  set previous $mode
 }
 if {$mode eq "text"} {
  pack .left.type .left.format -before .left.hint -fill x -pady {0 6}
  pack .left.decor .left.separator -before .left.hint -fill x -pady {0 6}
 } else {pack forget .left.decor .left.separator .left.type .left.format}
 pack forget .left.input .left.photos .left.columns
 .left.options.size configure -state [expr {$mode in {text columns} ? "normal" : "disabled"}]
 .left.hint configure -text [dict get {text {Текст для печати} qr {Текст или ссылка} barcode {Цифры и латинские символы ASCII} image {Порядок печати} columns {Колонки слева направо}} $mode]
 if {$mode eq "image"} {
  pack .left.photos -fill both -expand 1
  album::show
 } elseif {$mode eq "columns"} {
  columns::layout
  pack .left.columns -fill both -expand 1
 } else {
  pack .left.input -fill both -expand 1
  focus .left.input
 }
 schedule
}
proc buttons {} {
 global valid busy
 foreach w {.foot.print .foot.save} {$w configure -state [expr {$valid && !$busy ? "normal":"disabled"}]}
 foreach w {.top.test .top.addr .top.save} {$w configure -state [expr {$busy ? "disabled":"normal"}]}
}
# Estimate from the final raster at approximately 8 rows/mm.
proc tapeLength {rows} {
 return [string map {. ,} [format "Лента ≈ %.1f см" [expr {$rows/80.0}]]]
}
proc schedule {args} {
 draft::schedule
 global timer valid tape
 set tape ""
 set valid 0
 buttons
 after cancel $timer
 set timer [after 230 refresh]
}
proc refresh {} {
 global png exe valid mode size status details busy frameKeys checklist dir tape
 set tape ""
 set valid 0
 set details "Предпросмотр"
 paper configure -width 0 -height 0
 paper blank
 set value [.left.input get 1.0 end-1c]
 set style [lindex $frameKeys [.left.decor.select current]]
 if {($mode eq "image" && ![llength $::album::ids]) || ($mode ni {image columns} && [string trim $value] eq "")} {
  if {$mode eq "text" && $style ne "none"} {
   paper read [file join $dir $style.png] -format png -shrink
   .right.view configure -scrollregion {0 0 416 352}
   .right.view yview moveto 0
  }
  if {!$busy} {set status "Добавьте содержимое для печати"}
  return
 }
 if {[catch {
  file delete $png
  switch $mode {
   text {
    editor::preview $value $style
   }
   image {album::compose}
   columns {columns::preview}
   qr {exec $exe -preview $png -qr=$value}
   barcode {exec $exe -preview $png -barcode=$value}
  }
  if {$mode ne "image"} {paper read $png -format png -shrink}
  set h [image height paper]
  .right.view configure -scrollregion [list 0 0 416 [expr {$h+32}]]
  .right.view yview moveto 0
  set details "Предпросмотр     384 × $h точек"
  set tape [tapeLength $h]
  set valid 1
  if {$mode eq "image"} {
   set details "[llength $::album::ids] фото     384 × $h точек"
   album::scroll
  }
 } err]} {
  if {!$busy} {set status [lindex [split $err \n] 0]}
 } elseif {!$busy} {set status "Готово к печати"}
 buttons
}
proc exportPNG {} {
 global png status
 set dest [tk_getSaveFile -defaultextension .png -filetypes {{PNG .png}}]
 if {$dest ne ""} {
  if {[catch {file copy -force $png $dest} err]} {set status $err} else {set status "PNG сохранён"}
 }
}
proc savePrinter {} {
 global exe device status
 catch {exec $exe -save-device=$device} status
}
proc sendJob {action} {
 global busy valid exe device density dir png status output
 if {$busy || ($action eq "print" && !$valid)} return
 set cmd [list $exe -device=$device]
 if {$action eq "print"} {
  set job [file join $dir job.png]
  if {[catch {file copy -force $png $job} err]} {set status $err;return}
  lappend cmd -image=$job -density=$density
 } else {lappend cmd -status}
 if {[catch {open [list | {*}$cmd 2>@1] r} ch]} {set status $ch;return}
 set busy 1
 set status "Подключение к принтеру…"
 set output ""
 buttons
 fconfigure $ch -blocking 0 -encoding utf-8
 fileevent $ch readable [list readJob $ch]
}
proc readJob {ch} {
 global busy charge status output
 while {[gets $ch line]>=0} {
  set output $line
  if {[string match "Передано *" $line] || $line eq "Принтер завершает печать…"} {set status $line}
  if {[string match "Заряд*" $line]} {set charge $line;set status "Связь установлена"}
 }
 if {[eof $ch]} {
  fconfigure $ch -blocking 1
  if {[catch {close $ch} err] && $output eq ""} {set output $err}
  set status $output
  set busy 0
  buttons
 }
}
bind .left.input <<Modified>> {if {[.left.input edit modified]} {.left.input edit modified 0; schedule}}
trace add variable size write schedule
trace add variable device write {apply {{args} {set ::charge "Заряд —"}}}
trace add variable density write draft::schedule
editor::fonts
wm protocol . WM_DELETE_WINDOW draft::closeWindow
switchMode
draft::start
