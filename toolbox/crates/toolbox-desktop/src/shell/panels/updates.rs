use super::*;

impl Desk {
    pub(in crate::shell) fn check_update(&mut self, manual: bool) {
        let Some(api) = self.api.clone() else { return };
        #[cfg(windows)]
        {
            self.panels.managed_msi =
                std::env::current_exe().is_ok_and(|exe| exe.with_file_name("managed-msi.txt").is_file());
        }
        if api.blocked() {
            self.panels.required = true;
            self.modal = Some(Dialog::Update);
        }
        self.panels.update_note = "正在检查更新…".into();
        self.start("update", async move {
            match api.check_update().await {
                Ok(value) => Ok(Msg::Panel(Change::Update(value, manual))),
                Err(_) => Ok(Msg::Panel(Change::UpdateUnavailable(manual))),
            }
        })
    }
    pub(super) fn update_checked(&mut self, value: Option<Release>, manual: bool) {
        if let Some(release) = value {
            self.panels.required |= release.is_force;
            self.panels.update_note = format!("发现新版本 {}", release.version);
            self.panels.release = Some(release);
            if self.panels.required || self.modal.is_none() || manual {
                self.modal = Some(Dialog::Update);
            }
        } else if self.panels.required {
            self.panels.release = None;
            self.panels.update_note = "当前版本不可用，请联系售后获取安装包。".into();
        } else {
            self.panels.release = None;
            if matches!(self.modal, Some(Dialog::Update)) {
                self.modal = None;
                self.next_notice()
            }
            self.panels.update_note = "已是最新版本".into();
        }
    }
    pub(in crate::shell) fn download_update(&mut self, cx: &mut Context<Self>) {
        if self.panels.managed_msi && self.panels.release.is_some() {
            self.feedback("请使用新版 MSI 安装包升级。", true);
            cx.notify();
            return;
        }
        let Some(release) = self.panels.release.clone() else {
            self.check_update(true);
            cx.notify();
            return;
        };
        let api = self.api.clone().unwrap();
        let dir = self.storage.as_ref().unwrap().data_dir.join("installers");
        self.start("installer", async move {
            let path = api.download_update(&release, &dir).await?;
            Ok(Msg::Panel(Change::Installer(path)))
        });
        cx.notify()
    }
    pub(super) fn install(&mut self, path: PathBuf, cx: &mut Context<Self>) {
        #[cfg(windows)]
        let launched = std::process::Command::new(&path).spawn().is_ok();
        #[cfg(target_os = "macos")]
        let launched = std::process::Command::new("/usr/bin/open").arg(&path).spawn().is_ok();
        #[cfg(not(any(windows, target_os = "macos")))]
        let launched = {
            let _ = path;
            false
        };
        if launched {
            cx.quit()
        } else {
            self.feedback("无法启动安装程序，当前版本已保留。", true);
        }
    }
}
