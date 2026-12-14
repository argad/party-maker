const storageKey = "pm:theme";
export const themes = {
  gang: "Банда",
  classic: "Классика",
  phosphor: "Фосфор",
  arcade: "Аркада",
};

function initialTheme() {
  try {
    const saved = localStorage.getItem(storageKey);
    if (saved && Object.hasOwn(themes, saved)) return saved;
  } catch {
    // Без доступа к хранилищу используем тему по умолчанию.
  }
  return "gang";
}

let selected = $state(initialTheme());

export const theme = {
  get name() { return selected; },
  get gang() { return selected === "gang"; },
  select(name: string) {
    selected = name;
    try {
      localStorage.setItem(storageKey, name);
    } catch {
      // Выбор действует до закрытия страницы.
    }
  },
};
