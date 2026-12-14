package status

import "fmt"

const (
	Accepted  = "Принят"
	Diagnosis = "Диагностика"
	Repair    = "В ремонте"
	Ready     = "Готов"
	Issued    = "Выдан"
	Cancelled = "Отменён"
)

// CanMove разрешает только соседний шаг вперёд.
// «Отменён» доступен из «Принят» и «Диагностика».
// «В ремонте» требует подтверждённой цены.
func CanMove(from, to string, priceConfirmed bool) error {
	if from == to {
		return fmt.Errorf("статус уже «%s»", from)
	}
	if from == Issued || from == Cancelled {
		return fmt.Errorf("из статуса «%s» перейти нельзя", from)
	}
	switch to {
	case Diagnosis:
		if from != Accepted {
			return fmt.Errorf("в «Диагностику» можно перейти только из «Принят»")
		}
	case Repair:
		if from != Diagnosis {
			return fmt.Errorf("в «В ремонте» можно перейти только из «Диагностика»")
		}
		if !priceConfirmed {
			return fmt.Errorf("сначала нужно подтвердить цену")
		}
	case Ready:
		if from != Repair {
			return fmt.Errorf("в «Готов» можно перейти только из «В ремонте»")
		}
	case Issued:
		if from != Ready {
			return fmt.Errorf("в «Выдан» можно перейти только из «Готов»")
		}
	case Cancelled:
		if from != Accepted && from != Diagnosis {
			return fmt.Errorf("отменить можно только из «Принят» или «Диагностика»")
		}
	default:
		return fmt.Errorf("неизвестный статус")
	}
	return nil
}

func ClientPhrase(st, issuedLabel string) string {
	switch st {
	case Ready:
		return "Можно забирать."
	case Issued:
		if issuedLabel != "" {
			return "Забрали " + issuedLabel + "."
		}
		return "Забрали."
	case Cancelled:
		return "Отменён."
	default:
		return "Ещё в работе."
	}
}

func ReadyLine(address string) string {
	if address == "" {
		return "Устройство можно забирать."
	}
	return "Устройство можно забирать. " + address
}
