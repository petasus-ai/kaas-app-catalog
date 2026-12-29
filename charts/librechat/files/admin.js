// Waits for the database and makes the first administrator, if there is no account at all: LibreChat
// makes the first account an administrator's. It does what its own config/create-user.js does, but takes
// the password from a variable and does nothing on a database that has users.
const { createRequire } = require('module');
const load = createRequire('/app/config/create-user.js');
const mongoose = load('mongoose');

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

(async () => {
  for (;;) {
    try {
      const probe = mongoose.createConnection(process.env.MONGO_URI, { serverSelectionTimeoutMS: 5000 });
      await probe.asPromise();
      await probe.close();
      break;
    } catch (error) {
      console.log(`waiting for the database: ${error.message}`);
      await sleep(2000);
    }
  }
  await load('./connect')();
  const { User } = load('@librechat/data-schemas').createModels(mongoose);
  if ((await User.estimatedDocumentCount()) > 0) {
    console.log('there are accounts: nothing to do');
    process.exit(0);
  }
  const { registerUser } = load('~/server/services/AuthService');
  const { ADMIN_EMAIL: email, ADMIN_PASSWORD: password, ADMIN_NAME: name, ADMIN_USERNAME: username } = process.env;
  const result = await registerUser(
    { email, password, confirm_password: password, name, username },
    { emailVerified: true },
  );
  if (!result.userCreated) {
    console.error(`the administrator was not made: ${result.message}`);
    process.exit(1);
  }
  console.log(`made the administrator ${email}`);
  process.exit(0);
})().catch((error) => {
  console.error(error);
  process.exit(1);
});
