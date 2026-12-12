const at = (date: string) => new Date(date.length === 10 ? `${date}T12:00:00` : date);
const format = (options: Intl.DateTimeFormatOptions) => (date: string) =>
  new Intl.DateTimeFormat('en-GB', options).format(at(date));

export const longDate = format({ weekday: 'long', day: 'numeric', month: 'long' });
export const shortDate = format({ day: 'numeric', month: 'short' });
export const fullDate = format({ day: 'numeric', month: 'long', year: 'numeric' });
