package voice

type headsetSwitch struct {
	temporary, restore bool
	key                int32
}

func (h *headsetSwitch) control(st *State, kind string, key, activeKey int32, pause func() error, resume func(int32) error, signal func(string) error) error {
	if kind == "deaf" && !st.Deaf {
		if st.Self.IsServerMuteHeadset {
			return nil
		}
		h.restore = st.Mic && !h.temporary && activeKey == key
		h.key = activeKey
		if st.Mic {
			if err := pause(); err != nil {
				return err
			}
		}
		if err := signal("pauseHeadset"); err != nil {
			return err
		}
		st.Deaf = true
		return nil
	}
	if kind == "release" && (!h.temporary || !st.Mic) {
		return nil
	}
	if kind == "hold" && (st.Mic || key != 0 || st.Deaf || st.Self.IsServerMuteHeadset) {
		return nil
	}
	if st.Mic {
		return pause()
	}
	if st.Deaf {
		if st.Self.IsServerMuteHeadset {
			return nil
		}
		if err := signal("resumeHeadset"); err != nil {
			return err
		}
		st.Deaf = false
		restore := h.restore && h.key == key
		h.restore = false
		if kind == "deaf" && !restore {
			return nil
		}
	}
	if !st.Self.CanSpeak() || st.Status != "已连接" {
		return nil
	}
	if err := resume(key); err != nil {
		return err
	}
	h.temporary = kind == "hold"
	return nil
}
