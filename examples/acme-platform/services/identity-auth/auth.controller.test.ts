import { VerifyPasskeyAssertion, IssueSessionToken } from "./auth.controller";

export function testAuthPasskeyFlow(): boolean {
  const uid = VerifyPasskeyAssertion("valid_assertion_cbor");
  const token = IssueSessionToken(uid);
  return token.startsWith("tok_");
}
