import { accountDeletedSchema, profileSchema, sessionSchema } from "@campusos/api-contracts";
import { authedDownload, authedHttp, setSession } from "../../lib/session";

export const updateName = (display_name: string) => authedHttp("/me", profileSchema, { method: "PATCH", body: { display_name } });
export async function changePassword(current_password: string, new_password: string) {
  const s = await authedHttp("/auth/password", sessionSchema, { method: "POST", body: { current_password, new_password } });
  setSession(s);
  return s;
}
export const exportData = () => authedDownload("/me/export");
export const deleteAccount = (password: string) => authedHttp("/me", accountDeletedSchema, { method: "DELETE", body: { password } });
