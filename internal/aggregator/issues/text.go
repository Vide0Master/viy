package issues

import "strings"

// In the page's words; web/src/i18n.ts says the same. {a} is the agent, {d} the detail.
var words = map[string]map[string]string{
	"en": {
		"opened": "⚠️ Viy: something is wrong", "closed": "✅ Viy: no longer wrong",
		"agentOffline": "Agent {a} is offline", "agentBlocked": "Agent {a} sends far too much, its key is put aside ({d})",
		"agentAddress": "The key of agent {a} came from another address: {d}", "agentSettings": "Agent {a} could not apply its settings: {d}",
		"cpu": "{a}: the processor has been {d} busy for over 15 minutes", "agentVersion": "Agent {a} runs a different version than the aggregator: {d}",
		"disk": "{a}: the system disk is {d} full", "memory": "{a}: memory is {d} used",
		"mail": "Mail is not leaving: {d}", "push": "Browser notifications are not leaving: {d}",
		"telegram": "The Telegram bot fails: {d}", "backup": "The daily copy of the database was not made: {d}",
	},
	"uk": {
		"opened": "⚠️ Вій: щось не гаразд", "closed": "✅ Вій: уже гаразд",
		"agentOffline": "Агент {a} не на зв’язку", "agentBlocked": "Агент {a} шле занадто багато, його ключ тимчасово вимкнено ({d})",
		"agentAddress": "Ключ агента {a} прийшов з іншої адреси: {d}", "agentSettings": "Агент {a} не зміг застосувати налаштування: {d}",
		"cpu": "{a}: процесор понад 15 хвилин зайнятий на {d}", "agentVersion": "Агент {a} іншої версії, ніж агрегатор: {d}",
		"disk": "{a}: системний диск заповнений на {d}", "memory": "{a}: пам’ять зайнята на {d}",
		"mail": "Пошта не надсилається: {d}", "push": "Сповіщення в браузер не надсилаються: {d}",
		"telegram": "Telegram-бот не працює: {d}", "backup": "Щоденну копію бази не зроблено: {d}",
	},
	"ru": {
		"opened": "⚠️ Вий: что-то не так", "closed": "✅ Вий: уже в порядке",
		"agentOffline": "Агент {a} не на связи", "agentBlocked": "Агент {a} шлёт слишком много, его ключ временно отключён ({d})",
		"agentAddress": "Ключ агента {a} пришёл с другого адреса: {d}", "agentSettings": "Агент {a} не смог применить настройки: {d}",
		"cpu": "{a}: процессор больше 15 минут занят на {d}", "agentVersion": "Агент {a} другой версии, чем агрегатор: {d}",
		"disk": "{a}: системный диск заполнен на {d}", "memory": "{a}: память занята на {d}",
		"mail": "Почта не отправляется: {d}", "push": "Уведомления в браузер не отправляются: {d}",
		"telegram": "Telegram-бот не работает: {d}", "backup": "Ежедневная копия базы не сделана: {d}",
	},
}

// Text is one message about what began and what ended.
func Text(language string, opened, closed []Issue) string {
	w := words[language]
	if w == nil {
		w = words["en"]
	}
	var out []string
	section := func(heading string, list []Issue) {
		if len(list) == 0 {
			return
		}
		out = append(out, w[heading])
		for _, i := range list {
			line := strings.NewReplacer("{a}", i.Subject, "{d}", i.Detail).Replace(w[i.Kind])
			// What ended is named without the figures it ended with.
			if heading == "closed" {
				line = strings.NewReplacer("{a}", i.Subject, ": {d}", "", " ({d})", "", " {d}", "", "{d}", "").Replace(w[i.Kind])
			}
			out = append(out, "• "+line)
		}
	}
	section("opened", opened)
	section("closed", closed)
	text := []rune(strings.Join(out, "\n"))
	if len(text) > 4000 { // Telegram takes 4096
		text = append(text[:4000], '…')
	}
	return string(text)
}
