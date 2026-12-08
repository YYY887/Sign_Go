const encoder = new TextEncoder();

function encodeBase64(buffer) {
  return btoa(String.fromCharCode(...new Uint8Array(buffer)));
}

export async function encryptLoginCredentials(credentials, fetchChallenge) {
  if (!globalThis.isSecureContext || !globalThis.crypto?.subtle) {
    throw new Error("请通过 HTTPS 或本机地址打开管理台后登录");
  }
  const plaintext = encoder.encode(JSON.stringify(credentials));
  if (plaintext.length > 32 * 1024) {
    throw new Error("登录信息过长");
  }
  const { publicKey, challenge } = await fetchChallenge();
  try {
    const { subtle } = globalThis.crypto;
    const publicKeyBytes = Uint8Array.from(atob(publicKey), (char) => char.charCodeAt(0));
    const rsa = { name: "RSA-OAEP", hash: "SHA-256" };
    const recipient = await subtle.importKey("spki", publicKeyBytes, rsa, false, ["wrapKey"]);
    const key = await subtle.generateKey({ name: "AES-GCM", length: 256 }, true, ["encrypt"]);
    const iv = globalThis.crypto.getRandomValues(new Uint8Array(12));
    const [wrappedKey, ciphertext] = await Promise.all([
      subtle.wrapKey("raw", key, recipient, rsa),
      subtle.encrypt({ name: "AES-GCM", iv, additionalData: encoder.encode(challenge) }, key, plaintext),
    ]);
    return { challenge, wrappedKey: encodeBase64(wrappedKey), iv: encodeBase64(iv), ciphertext: encodeBase64(ciphertext) };
  } catch {
    throw new Error("登录参数加密失败，请刷新页面后重试");
  } finally {
    plaintext.fill(0);
  }
}
