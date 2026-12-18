//! Windows Credential Manager wrapper for desktop secrets (assistant API keys and PC liaison key).
use windows_sys::Win32::{
    Foundation::{GetLastError, ERROR_NOT_FOUND},
    Security::Credentials::{
        CredDeleteW, CredFree, CredReadW, CredWriteW, CREDENTIALW, CRED_PERSIST_LOCAL_MACHINE,
        CRED_TYPE_GENERIC,
    },
};

fn zeroize(bytes: &mut [u8]) {
    for b in bytes.iter_mut() {
        // SAFETY: valid aligned pointer within the mutable slice; prevents dead-store elimination.
        unsafe { std::ptr::write_volatile(b, 0) };
    }
    std::sync::atomic::compiler_fence(std::sync::atomic::Ordering::SeqCst);
}

fn target(scope: &str, name: &str) -> Vec<u16> {
    format!("Nestor/{scope}/{name}\0")
        .encode_utf16()
        .collect()
}

fn save_raw(scope: &str, name: &str, mut data: Vec<u8>) -> Result<(), &'static str> {
    let mut target_name = target(scope, name);
    let entry = CREDENTIALW {
        Type: CRED_TYPE_GENERIC,
        TargetName: target_name.as_mut_ptr(),
        Persist: CRED_PERSIST_LOCAL_MACHINE,
        CredentialBlob: data.as_mut_ptr(),
        CredentialBlobSize: data.len() as u32,
        ..Default::default()
    };
    // Both buffers live until this synchronous call returns.
    let ok = unsafe { CredWriteW(&entry, 0) };
    zeroize(&mut data);
    if ok == 0 {
        Err("vault")
    } else {
        Ok(())
    }
}

fn read_raw(scope: &str, name: &str, max_size: usize) -> Result<Option<Vec<u8>>, &'static str> {
    let target_name = target(scope, name);
    let mut entry = std::ptr::null_mut();
    // CredReadW owns all returned pointers until the single CredFree below.
    unsafe {
        if CredReadW(target_name.as_ptr(), CRED_TYPE_GENERIC, 0, &mut entry) == 0 {
            return if GetLastError() == ERROR_NOT_FOUND {
                Ok(None)
            } else {
                Err("vault")
            };
        }
        let blob = (*entry).CredentialBlob;
        let size = (*entry).CredentialBlobSize as usize;
        let result = if blob.is_null() || size == 0 || size > max_size {
            Err("vault")
        } else {
            Ok(Some(std::slice::from_raw_parts(blob, size).to_vec()))
        };
        CredFree(entry.cast());
        result
    }
}

fn remove_raw(scope: &str, name: &str) -> Result<(), &'static str> {
    let target_name = target(scope, name);
    // The target is NUL terminated and scoped to one entry.
    unsafe {
        if CredDeleteW(target_name.as_ptr(), CRED_TYPE_GENERIC, 0) == 0
            && GetLastError() != ERROR_NOT_FOUND
        {
            return Err("vault");
        }
    }
    Ok(())
}

pub(crate) fn save(provider: &str, key: &str, model: &str) -> Result<(), &'static str> {
    save_raw("Assistant", provider, format!("{model}\n{key}").into_bytes())
}

pub(crate) fn read(provider: &str) -> Result<Option<(String, String)>, &'static str> {
    let Some(mut bytes) = read_raw("Assistant", provider, 641)? else {
        return Ok(None);
    };
    let pair = if bytes.len() < 3 {
        None
    } else {
        std::str::from_utf8(&bytes)
            .ok()
            .and_then(|s| s.split_once('\n'))
            .filter(|(model, key)| crate::assistant::valid(model) && crate::assistant::valid_key(key))
            .map(|(model, key)| (model.to_owned(), key.to_owned()))
    };
    zeroize(&mut bytes);
    pair.map(Some).ok_or("vault")
}

pub(crate) fn remove(provider: &str) -> Result<(), &'static str> {
    remove_raw("Assistant", provider)
}

pub(crate) fn save_liaison_key(key: &str) -> Result<(), &'static str> {
    if key.is_empty() || key.len() > 256 {
        return Err("vault");
    }
    save_raw("Liaison", "pc", key.as_bytes().to_vec())
}

pub(crate) fn read_liaison_key() -> Result<Option<String>, &'static str> {
    let Some(mut bytes) = read_raw("Liaison", "pc", 256)? else {
        return Ok(None);
    };
    let key = std::str::from_utf8(&bytes)
        .ok()
        .filter(|s| !s.is_empty())
        .map(str::to_owned);
    zeroize(&mut bytes);
    key.map(Some).ok_or("vault")
}

pub(crate) fn remove_liaison_key() -> Result<(), &'static str> {
    remove_raw("Liaison", "pc")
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
