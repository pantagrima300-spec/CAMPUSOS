import * as SecureStore from "expo-secure-store";

const KEY = "campusos.refresh_token";
const OPTIONS: SecureStore.SecureStoreOptions = { keychainAccessible: SecureStore.AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY };

export const tokenStore = {
  get: (): Promise<string | null> => SecureStore.getItemAsync(KEY, OPTIONS),
  set: (value: string): Promise<void> => SecureStore.setItemAsync(KEY, value, OPTIONS),
  clear: (): Promise<void> => SecureStore.deleteItemAsync(KEY, OPTIONS),
};
