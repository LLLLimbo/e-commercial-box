use super::*;
pub fn verify_update(
    key: &str,
    signature: &str,
    platform: &str,
    version: &str,
    mut bytes: impl Read,
) -> Result<()> {
    let decode =
        |s: &str| String::from_utf8(STANDARD.decode(s.trim()).map_err(|_| invalid())?).map_err(|_| invalid());
    let key = PublicKey::decode(&decode(key)?).map_err(|_| invalid())?;
    let sig = Signature::decode(&decode(signature)?).map_err(|_| invalid())?;
    let mut verifier = key.verify_stream(&sig).map_err(|_| invalid())?;
    let mut buf = [0u8; 65536];
    loop {
        let n = bytes.read(&mut buf)?;
        if n == 0 {
            break;
        }
        verifier.update(&buf[..n]);
    }
    verifier.finalize().map_err(|_| invalid())?;
    if sig.trusted_comment() != format!("toolbox-desktop {platform} {version}") {
        return Err(invalid());
    }
    Ok(())
}
