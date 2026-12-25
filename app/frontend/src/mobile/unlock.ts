// The phone's screen lock (decision 0057): the browser asks for the
// owner's fingerprint, face or PIN (WebAuthn) and signs the server's
// challenge with a key that stays on the phone. The first time, it makes
// that key.
import type { UnlockAnswer, UnlockAsk } from '@goodegg/uncli-chat/lib/api'

export interface UnlockEnv {
  credentials: Pick<CredentialsContainer, 'create' | 'get'>
  available(): Promise<boolean> // a screen lock is set, and the browser can ask for it
}

export function unlockEnv(): UnlockEnv | null {
  if (!globalThis.isSecureContext || !globalThis.PublicKeyCredential || !navigator.credentials) return null
  return {
    credentials: navigator.credentials,
    available: () => PublicKeyCredential.isUserVerifyingPlatformAuthenticatorAvailable(),
  }
}

export function toBase64url(b: ArrayBuffer): string {
  return btoa(String.fromCharCode(...new Uint8Array(b))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

export function fromBase64url(s: string): Uint8Array<ArrayBuffer> {
  const bin = atob(s.replace(/-/g, '+').replace(/_/g, '/'))
  return Uint8Array.from(bin, c => c.charCodeAt(0))
}

const TIMEOUT_MS = 90_000 // within the server's two minutes

// answerUnlock asks for the screen lock. Refused or put away, the browser
// rejects with a NotAllowedError.
export async function answerUnlock(ask: UnlockAsk, env: UnlockEnv): Promise<UnlockAnswer> {
  const challenge = fromBase64url(ask.challenge)
  if (!ask.credential) {
    const made = (await env.credentials.create({
      publicKey: {
        challenge,
        rp: { id: ask.host, name: 'UNCLI' },
        user: { id: new TextEncoder().encode(ask.device), name: ask.name, displayName: ask.name },
        pubKeyCredParams: [{ type: 'public-key', alg: -7 }, { type: 'public-key', alg: -257 }], // ES256, RS256
        authenticatorSelection: { authenticatorAttachment: 'platform', userVerification: 'required', residentKey: 'discouraged' },
        attestation: 'none',
        timeout: TIMEOUT_MS,
      },
    })) as PublicKeyCredential
    const r = made.response as AuthenticatorAttestationResponse
    const key = r.getPublicKey()
    if (!key) throw new Error('no public key')
    return { credential: toBase64url(made.rawId), clientData: toBase64url(r.clientDataJSON), authData: toBase64url(r.getAuthenticatorData()), key: toBase64url(key) }
  }
  const got = (await env.credentials.get({
    publicKey: {
      challenge,
      rpId: ask.host,
      allowCredentials: [{ type: 'public-key', id: fromBase64url(ask.credential), transports: ['internal'] }],
      userVerification: 'required',
      timeout: TIMEOUT_MS,
    },
  })) as PublicKeyCredential
  const r = got.response as AuthenticatorAssertionResponse
  return { credential: toBase64url(got.rawId), clientData: toBase64url(r.clientDataJSON), authData: toBase64url(r.authenticatorData), signature: toBase64url(r.signature) }
}
