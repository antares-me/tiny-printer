namespace eval draft {
 variable active 0
 variable timer ""
 variable last ""
 variable path
}

proc draft::snapshot {} {
 set texts [array get ::content]
 if {$::mode ni {image columns}} {dict set texts $::mode [.left.input get 1.0 end-1c]}
 set photos {}
 foreach id $::album::ids {
  lappend photos [list $::album::s($id,file) $::album::s($id,turn) $::album::s($id,flip) $::album::s($id,crop)]
 }
 return [dict create version 1 columns [columns::snapshot] mode $::mode texts $texts size $::size density $::density \
   family $::editor::family direction $::editor::direction ranges [editor::ranges] whole $::editor::whole \
   frame [.left.decor.select current] checklist $::checklist photos $photos \
   selected [lsearch -exact $::album::ids $::album::current]]
}
proc draft::schedule {args} {
 variable active; variable timer
 if {!$active} return
 after cancel $timer
 set timer [after 500 draft::autosave]
}
proc draft::autosave {} {
 if {[catch {draft::save} err]} {set ::status "Ошибка сохранения черновика — $err"}
}
proc draft::save {} {
 variable path; variable last; variable active
 if {!$active} return
 set data [snapshot]
 if {$data eq $last} return
 set hasContent [llength [dict get $data photos]]
 dict for {tab value} [dict get $data texts] {
  if {$value ne ""} {set hasContent 1}
 }
 foreach item [lrange [dict get $data columns] 1 end] {
  if {[lindex $item 1] ne "" || [lindex $item 2] ne ""} {set hasContent 1}
 }
 if {$hasContent} {
  validate $data
  file mkdir [file dirname $path]
  set ch [file tempfile tmp [file join [file dirname $path] draft-XXXXXX]]
  try {
   try {
    fconfigure $ch -encoding utf-8 -translation lf
    puts -nonewline $ch $data
   } finally {close $ch}
   file rename -force $tmp $path
  } finally {file delete $tmp}
 } else {
  file delete $path
 }
 set last $data
}

proc draft::validate {data} {
 if {[dict get $data version] ne "1" || [dict get $data mode] ni {text qr barcode image columns}} {
  error "Неизвестный формат черновика"
 }
 if {[dict exists $data columns]} {
  set cols [dict get $data columns]
  if {[llength $cols]!=4 || [lindex $cols 0] ni {1:1 1:2 2:1 1:1:1}} {error "Неверная ширина колонок"}
  foreach item [lrange $cols 1 end] {
   if {[llength $item]!=3 || [lindex $item 0] ni $::columns::types} {error "Неверный тип колонки"}
  }
 }
 foreach tab {text barcode qr} {dict get $data texts $tab}
 foreach {key min max} {size 8 96 density 1 255 frame 0 7 checklist 0 1} {
  set value [dict get $data $key]
  if {![string is integer -strict $value] || $value<$min || $value>$max} {error "Неверное поле $key"}
 }
 if {[dict exists $data family]} {
  if {[dict get $data direction] ni {Поперёк Вдоль}} {error "Неверное направление печати"}
  foreach tag [dict get $data whole] {
   if {$tag ni $::editor::names} {error "Неверное начертание"}
  }
  dict for {tag pairs} [dict get $data ranges] {
   if {$tag ni $::editor::names || [llength $pairs]%2} {error "Неверное форматирование"}
   foreach index $pairs {
    if {![regexp {^[0-9]+[.][0-9]+$} $index]} {error "Неверная позиция в тексте"}
   }
  }
 }
 set selected [dict get $data selected]
 if {![string is integer -strict $selected]} {error "Неверный номер снимка"}
 foreach item [dict get $data photos] {
  lassign $item file turn flip crop
  if {[llength $item]!=4 || $file eq "" || $turn ni {0 1 2 3} || $flip ni {0 1} || [llength $crop]!=4} {error "Неверные параметры снимка"}
  foreach v $crop {if {![string is double -strict $v] || !($v>=0 && $v<=1)} {error "Неверная область фото"}}
  lassign $crop x y r b
  if {$x>=$r || $y>=$b} {error "Пустая область фото"}
 }
}
proc draft::restore {data} {
 validate $data
 foreach tab {text barcode qr} {set ::content($tab) [dict get $data texts $tab]}
 foreach key {size density checklist mode} {set ::$key [dict get $data $key]}
 .left.decor.select current [dict get $data frame]
 if {[dict exists $data family]} {
  set ::editor::family [dict get $data family]
  set ::editor::direction [dict get $data direction]
  set ::editor::saved [dict get $data ranges]
  set ::editor::whole [dict get $data whole]
 }
 if {[dict exists $data columns]} {columns::restore [dict get $data columns]}
 set ::previous image
 switchMode
 set paths {}
 foreach item [dict get $data photos] {lappend paths [lindex $item 0]}
 if {[llength $paths]} {
  album::insert $paths
  foreach id $::album::ids item [dict get $data photos] {
   lassign $item file ::album::s($id,turn) ::album::s($id,flip) ::album::s($id,crop)
  }
  album::selectIndex [expr {max(0,min([llength $paths]-1,[dict get $data selected]))}]
 }
}
proc draft::start {} {
 variable path; variable last; variable active
 if {[info exists ::env(XDG_CONFIG_HOME)] && [file pathtype $::env(XDG_CONFIG_HOME)] eq "absolute"} {
  set base $::env(XDG_CONFIG_HOME)
 } else {set base [file normalize ~/.config]}
 set path [file join $base tp draft]
 if {[file exists $path]} {
  if {[catch {
   set ch [open $path r]
   try {
    fconfigure $ch -encoding utf-8
    set data [read $ch]
   } finally {close $ch}
   validate $data
   if {[tk_messageBox -type yesno -icon question -default yes -message "Продолжить последнее задание?" -detail "Будут восстановлены текст и правки фотографий."] eq "yes"} {
    restore $data
   } else {file delete $path}
  } err]} {
   tk_messageBox -icon warning -message "Не удалось открыть черновик" -detail "$err\nАвтосохранение в этом окне отключено."
   return
  }
 }
 set last [snapshot]
 set active 1
}
proc draft::closeWindow {} {
 if {$::busy} {bell;return}
 if {[catch {save} err]} {
  if {[tk_messageBox -type yesno -default no -message "Закрыть окно без сохранения черновика?" -detail $err] ne "yes"} return
 }
 destroy .
}
