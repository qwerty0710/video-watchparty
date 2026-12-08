import { useState } from "react";
import { api, errorText } from "./api";
import { Button, ErrorNote, Field } from "./ui";

export function PremiumAccess({operatorKey, signedInEmail, onApplied}: {
 operatorKey: string; signedInEmail?: string; onApplied: () => Promise<unknown>;
}) {
 const [email, setEmail] = useState<string | null>(null);
 const [busy, setBusy] = useState(false);
 const [error, setError] = useState("");
 const [result, setResult] = useState("");
 const target = (email ?? signedInEmail ?? "").trim();
 async function change(premium: boolean) {
  setBusy(true); setError(""); setResult("");
  try {
   const result = await api<{email: string; premium: boolean}>("/demo/operator/entitlement", {email: target, premium}, {operatorKey});
   await onApplied();
   setResult("Premium " + (result.premium ? "enabled" : "disabled") + " for " + result.email + ".");
  } catch (e) {
   setError(errorText(e));
  } finally {
   setBusy(false);
  }
 }
 return <section className="panel" aria-labelledby="premium-access-title">
  <h3 id="premium-access-title">Premium access</h3>
  <p>Change this exact verified email account in the local sandbox. Seeded aliases use their own email addresses: hostA is host.a@example.test.</p>
  <Field label="Premium account email" type="email" value={email ?? signedInEmail ?? ""}
   placeholder="The email used to sign in" onChange={e => {setEmail(e.target.value); setResult("");}}/>
  {signedInEmail && <Button variant="ghost" disabled={busy} onClick={() => {setEmail(null); setResult("");}}>Use signed-in email</Button>}
  <div className="button-row">
   <Button disabled={busy || !target} onClick={() => void change(true)}>Premium on</Button>
   <Button variant="secondary" disabled={busy || !target} onClick={() => void change(false)}>Premium off</Button>
  </div>
  <ErrorNote>{error}</ErrorNote>
  {result && <p role="status">{result}</p>}
 </section>;
}
