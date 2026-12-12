//! Only the bundled assistant can request an operation, never a raw credential.
use windows_sys::Win32::{
    Foundation::{GetLastError, ERROR_NOT_FOUND},
    Security::Credentials::{
        CredDeleteW, CredFree, CredReadW, CredWriteW, CREDENTIALW, CRED_PERSIST_LOCAL_MACHINE,
        CRED_TYPE_GENERIC,
    },
};

fn target(provider: &str) -> Vec<u16> {
    format!("Nestor/Assistant/{provider}\0")
        .encode_utf16()
        .collect()
}

pub(super) fn save(provider: &str, key: &str, model: &str) -> Result<(), &'static str> {
    let mut name = target(provider);
    let mut data = format!("{model}\n{key}").into_bytes();
    let entry = CREDENTIALW {
        Type: CRED_TYPE_GENERIC,
        TargetName: name.as_mut_ptr(),
        Persist: CRED_PERSIST_LOCAL_MACHINE,
        CredentialBlob: data.as_mut_ptr(),
        CredentialBlobSize: data.len() as u32,
        ..Default::default()
    };
    // Both buffers live until this synchronous call returns.
    let ok = unsafe { CredWriteW(&entry, 0) };
    data.fill(0);
    if ok == 0 {
        Err("vault")
    } else {
        Ok(())
    }
}

pub(super) fn read(provider: &str) -> Result<Option<(String, String)>, &'static str> {
    let name = target(provider);
    let mut entry = std::ptr::null_mut();
    // CredReadW owns all returned pointers until the single CredFree below.
    unsafe {
        if CredReadW(name.as_ptr(), CRED_TYPE_GENERIC, 0, &mut entry) == 0 {
            return if GetLastError() == ERROR_NOT_FOUND {
                Ok(None)
            } else {
                Err("vault")
            };
        }
        let blob = (*entry).CredentialBlob;
        let size = (*entry).CredentialBlobSize as usize;
        let pair = if blob.is_null() || !(3..=641).contains(&size) {
            None
        } else {
            std::str::from_utf8(std::slice::from_raw_parts(blob, size))
                .ok()
                .and_then(|s| s.split_once('\n'))
                .filter(|(model, key)| super::valid(model) && super::valid_key(key))
                .map(|(model, key)| (model.to_owned(), key.to_owned()))
        };
        CredFree(entry.cast());
        pair.map(Some).ok_or("vault")
    }
}

pub(super) fn remove(provider: &str) -> Result<(), &'static str> {
    let name = target(provider);
    // The target is NUL terminated and scoped to one provider.
    unsafe {
        if CredDeleteW(name.as_ptr(), CRED_TYPE_GENERIC, 0) == 0
            && GetLastError() != ERROR_NOT_FOUND
        {
            return Err("vault");
        }
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    #[test]
    #[ignore = "uses a temporary entry in Windows Credential Manager"]
    fn round_trip() {
        let id = format!(
            "test-{}-{}",
            std::process::id(),
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap()
                .as_nanos()
        );
        assert!(super::read(&id).unwrap().is_none());
        super::save(&id, "fixture", "demo").unwrap();
        let result = super::read(&id);
        super::remove(&id).unwrap();
        assert!(result
            .unwrap()
            .is_some_and(|(m, k)| m == "demo" && k == "fixture"));
        assert!(super::read(&id).unwrap().is_none());
    }
}
