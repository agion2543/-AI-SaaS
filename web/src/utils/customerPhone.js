// P0-B: staff receive masked customer phones (e.g. 138****8000) from the API.
// A masked value must never be dialled or copied as if it were a real number;
// only a plain digit number (owner view) is contactable.
export const isContactableCustomerPhone = (phone) => /^\+?\d{7,15}$/.test(String(phone || '').trim())
